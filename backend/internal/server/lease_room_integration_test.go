//go:build integration

package server_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

var (
	leasePropertyEnded = apigen.FieldError{Field: "roomId", Code: "leasing.lease_property_ended", Message: "此物業已結束代管，不能新增租約"}
	leaseRoomInactive  = apigen.FieldError{Field: "roomId", Code: "leasing.lease_room_inactive", Message: "此房間已停用，不能新增租約"}
)

func leaseAuditStart(t *testing.T, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) int64 {
	t.Helper()
	var before int64
	if err := db.QueryRow(t.Context(), "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
		t.Fatal(err)
	}
	return before
}

func checkLeaseRefusal(t *testing.T, tx pgx.Tx, rec *httptest.ResponseRecorder, room, key string, before int64) {
	t.Helper()
	wantLeaseRefused(t, rec.Body.Bytes())
	checkLeaseCounts(t, tx, room, 0, 0)
	// The concurrent room or property change has its own audit entry.
	var audits, keys, markers int
	err := tx.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM platform_audit_log WHERE id > $1 AND action = 'leasing.lease.create'),
		count(*), count(*) FILTER (WHERE actor_id = $2 AND action = 'leasing.lease.create'
			AND refused AND request_hash IS NULL AND result IS NULL)
		FROM platform_idempotency_key WHERE key = $3`, before, activeID, key).Scan(&audits, &keys, &markers)
	if err != nil || audits != 0 || keys != 1 || markers != 1 {
		t.Errorf("audits = %d, keys = %d, refusal markers = %d, %v, want 0, 1, 1", audits, keys, markers, err)
	}
}

func checkBlockedLease(t *testing.T, tx pgx.Tx, s contractServer, in leaseTerms, want apigen.FieldError) {
	t.Helper()
	c := loadContract(t)
	bad := in
	bad.TenantID, bad.EndDate, bad.BillingHalfMonths = unknownID, "2025-12-31", 1
	for _, tc := range []struct {
		name  string
		input leaseTerms
	}{
		{"other-field-errors", bad},
		{"otherwise-valid", in},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := tc.name + "-" + in.RoomID
			before := leaseAuditStart(t, tx)
			req, rec := s.send(tc.input.request(asStaff, key))
			c.validate(t, req, rec)
			wantRoomError(t, rec, 409, want)
			checkLeaseRefusal(t, tx, rec, in.RoomID, key, before)
		})
	}
}

func TestLEASE_014_CreateLeaseEndedProperty(t *testing.T) {
	tx, s, in := leaseFixture(t)
	propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
	checkBlockedLease(t, tx, s, in, leasePropertyEnded)
}

func TestLEASE_024_CreateLeaseInactiveRoom(t *testing.T) {
	tx, s, in := leaseFixture(t)
	roomResponse(t, s, roomCommand(asAdmin, in.RoomID, "deactivate"), 200)
	checkBlockedLease(t, tx, s, in, leaseRoomInactive)
}

func TestLEASE_014_EndedPropertyBeforeInactiveRoom(t *testing.T) {
	tx, s, in := leaseFixture(t)
	roomResponse(t, s, roomCommand(asAdmin, in.RoomID, "deactivate"), 200)
	propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
	checkBlockedLease(t, tx, s, in, leasePropertyEnded)
}

func TestLEASE_014_CreateLeaseAfterManagementRestored(t *testing.T) {
	tx, s, in := leaseFixture(t)
	propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
	propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "restore"), 200)
	checkStoredLease(t, tx, postLease(t, s, in, asStaff, in.RoomID))
}

func TestLEASE_024_CreateLeaseAfterRoomRestored(t *testing.T) {
	tx, s, in := leaseFixture(t)
	roomResponse(t, s, roomCommand(asAdmin, in.RoomID, "deactivate"), 200)
	roomResponse(t, s, roomCommand(asAdmin, in.RoomID, "restore"), 200)
	checkStoredLease(t, tx, postLease(t, s, in, asStaff, in.RoomID))
}
