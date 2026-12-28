//go:build integration

package server_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

const (
	roomInUseReason  = "此房間有租約，不能刪除"
	roomLeasedReason = "此房間有租約，不能停用"
)

func wantLeaseConflict(t *testing.T, s contractServer, r contractRequest, code, message string) {
	t.Helper()
	req, rec := s.send(r)
	loadContract(t).validate(t, req, rec)
	if rec.Code != 409 {
		t.Fatalf("%s %s = %d %s, want 409 %s (%s)", r.method, r.path, rec.Code, rec.Body, code, message)
	}
	p := decodeProblem(t, rec)
	if p.Status != 409 || p.Code != code || p.Title != message {
		t.Errorf("%s %s = %d %s, want 409 %s (%s)", r.method, r.path, rec.Code, rec.Body, code, message)
	}
}

func TestLEASE_024_RoomLeasePeriods(t *testing.T) {
	for _, period := range []struct {
		name       string
		start, end int
	}{
		{"future", 10, 40}, {"active", -15, 15}, {"expired", -40, -10},
	} {
		t.Run(period.name, func(t *testing.T) {
			tx, s := roomTestServer(t)
			id := addRoom(t, tx, pendingID, "101")
			insertLeaseRow(t, tx, `INSERT INTO leasing_lease
				(room_id, tenant_id, start_date, end_date, cycle, monthly_rent, billing_half_months)
				VALUES ($1, $2, CURRENT_DATE + $3::int, CURRENT_DATE + $4::int, 'monthly', 8000, 2)
				RETURNING id`, id, inactiveID, period.start, period.end)
			t.Run("LEASE-025 delete", func(t *testing.T) {
				wantLeaseConflict(t, s, deleteRoom(asAdmin, id), "leasing.room_in_use", roomInUseReason)
			})
			t.Run("LEASE-024 deactivate", func(t *testing.T) {
				wantLeaseConflict(t, s, roomCommand(asStaff, id, "deactivate"), "leasing.room_leased", roomLeasedReason)
			})
			if got := roomResponse(t, s, viewRoom(asAdmin, id), 200); got.Status != "rentable" {
				t.Errorf("room status after refusals = %s, want rentable", got.Status)
			}
		})
	}
}

func checkLeasedRoomActions(t *testing.T, item actionResponse, actor string, status apigen.RoomStatus) {
	t.Helper()
	allowed := []string{"leasing.room.update"}
	var blocked []blockedAction
	if status == "rentable" {
		blocked = append(blocked, blockedAction{"leasing.room.deactivate", roomLeasedReason})
	} else {
		allowed = append(allowed, "leasing.room.restore")
	}
	if actor == asAdmin {
		blocked = append(blocked, blockedAction{"leasing.room.delete", roomInUseReason})
	}
	// The contract does not prescribe the order of blocked actions.
	if len(item.BlockedActions) == 2 && item.BlockedActions[0].Action == "leasing.room.delete" {
		slices.Reverse(item.BlockedActions)
	}
	item.check(t, allowed, blocked...)
}

func TestLEASE_024_RoomLeaseActions(t *testing.T) {
	for _, actor := range []string{asAdmin, asStaff} {
		t.Run(actor, func(t *testing.T) {
			tx, s := roomTestServer(t)
			id := roomResponse(t, s, createRoom(actor, "leased", pendingID, "101", "suite"), 201).Id.String()
			free := addRoom(t, tx, activeID, "102")
			write := func(r contractRequest, status apigen.RoomStatus) apigen.Room {
				t.Helper()
				got := roomResponse(t, s, r, 200)
				if got.Id.String() != id || got.Status != status {
					t.Fatalf("%s = %+v, want room %s %s", r.path, got, id, status)
				}
				return got
			}
			// Only a room without leases can return a successful deactivation.
			disabled := write(roomCommand(actor, id, "deactivate"), "inactive")
			inactive := []string{"leasing.room.update", "leasing.room.restore"}
			rentable := []string{"leasing.room.update", "leasing.room.deactivate"}
			if actor == asAdmin {
				inactive = append(inactive, "leasing.room.delete")
				rentable = append(rentable, "leasing.room.delete")
			}
			if !slices.Equal(disabled.AllowedActions, inactive) || disabled.BlockedActions == nil || len(disabled.BlockedActions) != 0 {
				t.Errorf("deactivated = %+v, want %v and no blocked actions", disabled, inactive)
			}

			addLease(t, tx, id)
			_, rec := s.send(roomCommand(actor, id, "deactivate"))
			wantRoomStateError(t, rec)
			reads := func(status apigen.RoomStatus) {
				t.Helper()
				checkListAndViewActions(t, s, actor, "/rooms", []string{id, free}, func(item actionResponse) {
					if item.ID == free {
						item.check(t, rentable)
					} else {
						checkLeasedRoomActions(t, item, actor, status)
					}
				})
			}
			reads("inactive")
			if actor == asAdmin {
				t.Run("LEASE-025 inactive room with lease", func(t *testing.T) {
					wantLeaseConflict(t, s, deleteRoom(actor, id), "leasing.room_in_use", roomInUseReason)
				})
			}
			restored := write(roomCommand(actor, id, "restore"), "rentable")
			reads("rentable")
			update := roomUpdateWith(t, updateRoom(actor, id, "103"), map[string]any{
				"rents": []any{rentInput("quarterly", 9000, 6)},
			})
			updated := write(update, "rentable")
			want := apigen.RoomRent{Cycle: "quarterly", MonthlyRent: 9000, BillingHalfMonths: 6, AmountDue: 27000}
			if updated.Number != "103" || !slices.Equal(updated.Rents, []apigen.RoomRent{want}) {
				t.Errorf("room details or pricing not updated: %+v", updated)
			}
			checkRoomReads(t, s, actor, updated)
			for _, room := range []apigen.Room{restored, updated} {
				item := actionResponse{ID: id, AllowedActions: room.AllowedActions}
				for _, b := range room.BlockedActions {
					item.BlockedActions = append(item.BlockedActions, blockedAction(b))
				}
				checkLeasedRoomActions(t, item, actor, room.Status)
			}
			for _, b := range updated.BlockedActions {
				switch b.Action {
				case "leasing.room.deactivate":
					wantLeaseConflict(t, s, roomCommand(actor, id, "deactivate"), "leasing.room_leased", b.Reason)
				case "leasing.room.delete":
					wantLeaseConflict(t, s, deleteRoom(actor, id), "leasing.room_in_use", b.Reason)
				}
			}
		})
	}
}

func TestLEASE_025_DeleteRoomWithoutLeases(t *testing.T) {
	tx, s := roomTestServer(t)
	addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	expectRoomDeleted(t, s, addRoom(t, tx, pendingID, "102"))
}

type roomLeaseTrace struct{ statements []string }

func (tr *roomLeaseTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	sql := strings.Join(strings.Fields(strings.ToLower(data.SQL)), " ")
	if strings.Contains(sql, "leasing_room") || strings.Contains(sql, "leasing_lease") {
		tr.statements = append(tr.statements, sql)
	}
	return ctx
}

func (*roomLeaseTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestLEASE_025_RoomLeaseCheckOrder(t *testing.T) {
	ctx := t.Context()
	pool := openDB(t)
	property := managedRoomProperty(t, pool)
	trace := &roomLeaseTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	s := facilityServer(t, pool, tx)
	for _, tc := range []struct {
		name    string
		request contractRequest
		status  int
		write   string
	}{
		{"LEASE-024 deactivate", roomCommand(asStaff, addRoom(t, tx, property, "101"), "deactivate"), 200, "update leasing_room "},
		{"LEASE-025 delete", deleteRoom(asAdmin, addRoom(t, tx, property, "102")), 204, "delete from leasing_room "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace.statements = nil
			_, rec := s.send(tc.request)
			// A subquery in the locking statement would share its pre-lock snapshot.
			lock, read, write := -1, -1, -1
			for i, sql := range trace.statements {
				if strings.Contains(sql, "from leasing_room ") && strings.Contains(sql, "for update") {
					lock = i
				}
				if lock >= 0 && read < 0 && strings.Contains(sql, "leasing_lease") {
					read = i
				}
				if strings.Contains(sql, tc.write) {
					write = i
				}
			}
			if rec.Code != tc.status || lock < 0 || read <= lock || write <= read {
				t.Errorf("HTTP %d, want %d and room lock, separate lease read, then write: %q", rec.Code, tc.status, trace.statements)
			}
		})
	}
}
