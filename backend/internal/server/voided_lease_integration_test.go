//go:build integration

package server_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

// Seed the persisted state directly. No lease void command is needed.
func markLeaseVoided(t *testing.T, tx pgx.Tx, lease, actor, at, reason string) {
	t.Helper()
	tag, err := tx.Exec(t.Context(), `UPDATE leasing_lease
		SET voided_by=$2, voided_at=$3, void_reason=$4 WHERE id=$1`, lease, actor, at, reason)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("void lease %s: %v, %v", lease, tag, err)
	}
}

func voidedLeaseFixture(t *testing.T) (pgx.Tx, contractServer, leaseTerms, string) {
	t.Helper()
	tx, s, in := receiptFixture(t)
	id := postLease(t, s, in, asStaff, "original").ID
	markLeaseVoided(t, tx, id, adminID, "2026-01-01T02:00:00Z", "房號錯誤")
	return tx, s, in, id
}

func TestLEASE_031_ReplaceVoidedLease(t *testing.T) {
	tx, s, in, original := voidedLeaseFixture(t)
	replacement := postLease(t, s, in, asStaff, "replacement")
	if replacement.ID == original {
		t.Fatal("expected a new lease")
	}
	checkLeaseCounts(t, tx, in.RoomID, 2, 2*len(replacement.RentCharges))
	detail, _ := readDetails(t, s, replacement.ID)
	if detail.OtherLeases == nil || len(detail.OtherLeases) != 0 {
		t.Errorf("other leases include the voided lease: %+v", detail.OtherLeases)
	}
	_, rec := s.send(in.request(asStaff, "third"))
	wantRoomError(t, rec, 409, overlapError)
}

func TestLEASE_024_VoidedLeaseRoom(t *testing.T) {
	_, s, in, _ := voidedLeaseFixture(t)
	checkListAndViewActions(t, s, asAdmin, "/rooms", []string{in.RoomID}, func(item actionResponse) {
		item.check(t, []string{"leasing.room.update", "leasing.room.deactivate"},
			blockedAction{"leasing.room.delete", roomInUseReason})
	})
	t.Run("LEASE-025 cannot delete room with only a voided lease", func(t *testing.T) {
		wantLeaseConflict(t, s, deleteRoom(asAdmin, in.RoomID), "leasing.room_in_use", roomInUseReason)
	})
	if got := roomResponse(t, s, roomCommand(asStaff, in.RoomID, "deactivate"), 200); got.Status != "inactive" {
		t.Errorf("after deactivation: %+v", got)
	}
}

func TestLEASE_034_VoidedLeaseTenant(t *testing.T) {
	tx, s, in, _ := voidedLeaseFixture(t)
	reject := func(t *testing.T, r contractRequest, status int, want apigen.FieldError) {
		t.Helper()
		req, rec := s.send(r)
		loadContract(t).validate(t, req, rec)
		if rec.Code != status {
			t.Fatalf("%s = %d %s, want %d", req.Method, rec.Code, rec.Body, status)
		}
		checkTenantProblem(want)(t, rec.Body.Bytes())
		checkTenantDetails(t, tx, in.TenantID, "王明", "9", "passport", tenantPassport(in.TenantID))
	}
	t.Run("LEASE-034 remove phones", func(t *testing.T) {
		reject(t, updateParty(asAdmin, in.TenantID, removeTenantPhones), 422, tenantPhoneRequired)
	})
	t.Run("LEASE-034 clear identity", func(t *testing.T) {
		reject(t, updateParty(asAdmin, in.TenantID, clearTenantIdentity), 422, tenantIdentityRequired)
	})
	t.Run("LEASE-007 delete tenant", func(t *testing.T) {
		reject(t, deleteParty(asAdmin, in.TenantID), 409, partyHasLease)
	})
}

func TestLEASE_038_VoidedLeaseWorkbench(t *testing.T) {
	tx, s := workbenchServer(t)
	room := addRoom(t, tx, pendingID, "A101")
	id := addWorkbenchLease(t, tx, room, -1, 30)
	workbenchRent(t, tx, id, "2026-12-31")
	if _, err := tx.Exec(t.Context(), "INSERT INTO leasing_party_phone(party_id, position, number) VALUES ($1,1,'0912-345678')", inactiveID); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"?view=expiring", "?view=due", "?q=王明", "?q=0912"} {
		workbench(t, s, asStaff, query, 1, "A101")
	}
	handler := addHandler(t, tx, "void@example.test")
	markLeaseVoided(t, tx, id, handler, "2026-01-01T02:00:00Z", "重複")
	for _, query := range []string{"?view=all", "?view=vacant", "?q=A101", "?roomId=" + room} {
		row := workbench(t, s, asStaff, query, 1, "A101").Items[0]
		if row.Lease != nil || row.Due != nil {
			t.Errorf("%s: expected a vacant room, got %+v", query, row)
		}
	}
	workbench(t, s, asStaff, "?view=expiring", 0)
	workbench(t, s, asStaff, "?q=王明", 0)
	workbench(t, s, asStaff, "?q=0912", 0)
	t.Run("LEASE-046 voided lease with overdue rent", func(t *testing.T) {
		workbench(t, s, asStaff, "?view=due", 0)
	})
	// A voided lease must not affect row numbering or the successor flag.
	next := addWorkbenchLease(t, tx, room, 31, 60)
	last := addWorkbenchLease(t, tx, room, 61, 90)
	markLeaseVoided(t, tx, last, handler, "2026-01-02T02:00:00Z", "租期錯誤")
	for _, query := range []string{"", "?q=A101", "?view=expiring"} {
		got := workbench(t, s, asStaff, query, 1, "A101").Items[0].Lease
		if got == nil || got.Id.String() != next || got.HasNext {
			t.Errorf("%s: expected only %s without a successor, got %+v", query, next, got)
		}
	}
}

func TestLEASE_037_VoidedOverridesDates(t *testing.T) {
	for _, tc := range []struct{ status, start, end string }{
		{"expired", "2025-12-01", "2025-12-31"},
		{"active", "2026-01-01", "2026-01-31"},
		{"upcoming", "2026-02-01", "2026-02-28"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			tx, s, in := receiptFixture(t)
			in.StartDate, in.EndDate = tc.start, tc.end
			id := postLease(t, s, in, asStaff, "lease").ID
			before, _ := readDetails(t, s, id)
			if string(before.Status) != tc.status {
				t.Fatalf("status before void = %s", before.Status)
			}
			markLeaseVoided(t, tx, id, activeID, "2026-01-01T02:00:00Z", "誤建")
			after, _ := readDetails(t, s, id)
			if after.Status != "voided" {
				t.Errorf("status after void = %s", after.Status)
			}
		})
	}
}

func TestLEASE_049_VoidedLeaseCollections(t *testing.T) {
	tx, s, id, charges := adjustmentFixture(t)
	t.Run("missing lease", func(t *testing.T) { checkMissingLease(t, &s) })
	// Retain an actionable deposit receipt to exercise the lease-level guard
	// independently of the receipt's own void status.
	receipt := insertLeaseRow(t, tx, insertPayment, charges[2], 9300, adminID, false)
	markLeaseVoided(t, tx, id, activeID, "2026-01-01T02:00:00Z", "誤建")
	for _, tc := range voidedLeaseContractCases(id, charges[0], receipt) {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(tc.req)
			loadContract(t).validate(t, req, rec)
			if rec.Code != tc.status {
				t.Fatalf("got %d %s, want %d", rec.Code, rec.Body, tc.status)
			}
			if tc.check != nil {
				tc.check(t, rec.Body.Bytes())
			} else {
				wantVoidProblem(t, rec, tc.status, apigen.FieldError{Code: tc.code, Message: "此租約已作廢"})
			}
		})
	}
	checkBalance(t, tx, charges[0], chargeBalance{5800, 0, 5800, false})
	var voids int
	if err := tx.QueryRow(t.Context(), "SELECT count(*) FROM leasing_receipt_void WHERE receipt_id=$1", receipt).Scan(&voids); err != nil || voids != 0 {
		t.Errorf("receipt voids = %d, %v, want none", voids, err)
	}
}

func TestLEASE_049_VoidedBeforeReceiptConflicts(t *testing.T) {
	tx, s, id, charges := adjustmentFixture(t)
	receipt := insertLeaseRow(t, tx, insertPayment, charges[2], 9300, adminID, false)
	insertLeaseRow(t, tx, insertVoid, receipt, activeID, "誤建", nil)
	markLeaseVoided(t, tx, id, activeID, "2026-01-01T02:00:00Z", "誤建")
	for _, r := range []contractRequest{
		voidReceipt(asAdmin, id, receipt, "重複"),
		createReceipts(id, "over", "cash", "2026-01-01", receiptItem{charges[0], 5801, false}),
	} {
		wantLeaseConflict(t, s, r, "leasing.lease_already_voided", "此租約已作廢")
	}
}

func TestLEASE_049_RoomVoidedLeases(t *testing.T) {
	tx, s, in := receiptFixture(t)
	// The newest void has the earliest lease start and was inserted first.
	first := insertLeaseRow(t, tx, insertLease, in.RoomID, adminID, "2025-10-01", "2025-10-31", "monthly", 6000, 2)
	second := insertLeaseRow(t, tx, insertLease, in.RoomID, inactiveID, "2025-11-01", "2025-11-30", "monthly", 6000, 2)
	third := insertLeaseRow(t, tx, insertLease, in.RoomID, inactiveID, "2025-12-01", "2025-12-31", "monthly", 6000, 2)
	postLease(t, s, in, asStaff, "current")
	if got := roomView(t, s, asStaff, in.RoomID)["voidedLeases"]; !reflect.DeepEqual(got, []any{}) {
		t.Fatalf("before voids = %v, want []", got)
	}
	markLeaseVoided(t, tx, second, activeID, "2025-12-31T12:00:00Z", "誤建")
	markLeaseVoided(t, tx, third, adminID, "2026-01-01T03:00:00Z", "重複")
	markLeaseVoided(t, tx, first, adminID, "2026-01-01T12:00:00Z", "租期錯誤")
	other := addRoom(t, tx, pendingID, "102")
	markLeaseVoided(t, tx, addLease(t, tx, other), adminID, "2026-01-01T13:00:00Z", "其他房間")

	req, rec := s.send(viewRoom(asStaff, in.RoomID))
	loadContract(t).validate(t, req, rec)
	type entry struct {
		TenantName, StartDate, EndDate, VoidedByName, Reason string
		VoidedAt                                             time.Time
	}
	var room struct{ VoidedLeases []entry }
	want := []entry{
		{"三和置業", "2025-10-01", "2025-10-31", "管理員", "租期錯誤", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)},
		{"王明", "2025-12-01", "2025-12-31", "管理員", "重複", time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)},
		{"王明", "2025-11-01", "2025-11-30", "員工", "誤建", time.Date(2025, 12, 31, 12, 0, 0, 0, time.UTC)},
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &room) != nil || !reflect.DeepEqual(room.VoidedLeases, want) {
		t.Errorf("room = %d %s, want voided leases %+v", rec.Code, rec.Body, want)
	}
}
