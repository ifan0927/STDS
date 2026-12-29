//go:build integration

package server_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/apigen"
)

func concurrentLeaseFixture(t *testing.T, pool *pgxpool.Pool) (string, leaseTerms) {
	t.Helper()
	property := managedRoomProperty(t, pool)
	s := facilityServer(t, pool, pool)
	room := roomResponse(t, s, createRoom(asStaff, "room-"+property, property, "101", "suite"), 201)
	in := monthlyLease(room.Id.String())
	if err := pool.QueryRow(t.Context(), "INSERT INTO leasing_party(category, name) VALUES ('person', '林青') RETURNING id").Scan(&in.TenantID); err != nil {
		t.Fatal(err)
	}
	// Run before managedRoomProperty removes the room, property and landlord.
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, `DELETE FROM leasing_charge WHERE lease_id IN
			(SELECT id FROM leasing_lease WHERE room_id = $1)`, in.RoomID); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, "DELETE FROM leasing_lease WHERE room_id = $1", in.RoomID); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, "DELETE FROM leasing_party WHERE id = $1", in.TenantID); err != nil {
			t.Error(err)
		}
	})
	setTenantDetails(t, pool, in.TenantID)
	return property, in
}

func TestLEASE_014_CreateLeaseLockOrder(t *testing.T) {
	pool := openDB(t)
	_, in := concurrentLeaseFixture(t, pool)
	trace := &leaseTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	postLease(t, facilityServer(t, pool, conn), in, asStaff, in.RoomID)
	firstLock := func(table string) int {
		return slices.IndexFunc(trace.statements, func(sql string) bool {
			return strings.Contains(sql, "from "+table+" ") && strings.Contains(sql, "for update")
		})
	}
	property, room, party := firstLock("leasing_property"), firstLock("leasing_room"), firstLock("leasing_party")
	if property < 0 || room <= property || party <= room {
		t.Errorf("want property, room, then party locks: %q", trace.statements)
	}
}

func TestLEASE_024_ConcurrentLeaseAndRoomChanges(t *testing.T) {
	missing := apigen.FieldError{Field: "roomId", Code: "leasing.lease_room_unknown", Message: "找不到此房間，請重新選擇"}
	for _, tc := range []struct {
		name, verb     string
		leaseFirst     bool
		changeStatus   int
		changeConflict string
		leaseStatus    int
		leaseError     apigen.FieldError
		room, property string
	}{
		{"LEASE-025 delete first", "delete", false, 204, "", 422, missing, "deleted", "managed"},
		{"LEASE-025 lease before delete", "delete", true, 409, "leasing.room_in_use", 201, apigen.FieldError{}, "rentable", "managed"},
		{"LEASE-024 deactivate first", "deactivate", false, 200, "", 409, leaseRoomInactive, "inactive", "managed"},
		{"LEASE-024 lease before deactivation", "deactivate", true, 409, "leasing.room_leased", 201, apigen.FieldError{}, "rentable", "managed"},
		{"LEASE-014 end first", "end", false, 200, "", 409, leasePropertyEnded, "rentable", "ended"},
		{"LEASE-014 lease before end", "end", true, 200, "", 201, apigen.FieldError{}, "rentable", "ended"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			pool := openDB(t)
			property, in := concurrentLeaseFixture(t, pool)
			create := in.request(asStaff, "lease-"+in.RoomID)
			change := roomCommand(asAdmin, in.RoomID, "deactivate")
			switch tc.verb {
			case "delete":
				change = deleteRoom(asAdmin, in.RoomID)
			case "end":
				change = propertyCommand(asAdmin, property, "end")
			}

			first, second, status := change, create, tc.changeStatus
			if tc.leaseFirst {
				first, second, status = create, change, tc.leaseStatus
			}
			before := leaseAuditStart(t, pool)
			rec := runBlockedPropertyRequest(t, ctx, pool, first, second, status, "")
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(t.Context()) }()
			if tc.leaseFirst {
				if rec.Code != tc.changeStatus || tc.changeConflict != "" && decodeProblem(t, rec).Code != tc.changeConflict {
					t.Fatalf("%s = %d %s, want %d %s", tc.verb, rec.Code, rec.Body, tc.changeStatus, tc.changeConflict)
				}
				checkLeaseCounts(t, tx, in.RoomID, 1, 3)
			} else {
				wantRoomError(t, rec, tc.leaseStatus, tc.leaseError)
				checkLeaseRefusal(t, tx, rec, in.RoomID, create.idempotencyKey, before)
			}

			var roomStatus, propertyStatus string
			err = tx.QueryRow(ctx, `SELECT coalesce(r.status, 'deleted'), p.status FROM leasing_property p
				LEFT JOIN leasing_room r ON r.property_id = p.id AND r.id = $1 WHERE p.id = $2`,
				in.RoomID, property).Scan(&roomStatus, &propertyStatus)
			if err != nil || roomStatus != tc.room || propertyStatus != tc.property {
				t.Errorf("room = %s, property = %s, %v, want %s and %s", roomStatus, propertyStatus, err, tc.room, tc.property)
			}
		})
	}
}
