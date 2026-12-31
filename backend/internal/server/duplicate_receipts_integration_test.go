//go:build integration

package server_test

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

var possibleDuplicate = apigen.FieldError{
	Code: "leasing.receipt_possible_duplicate", Message: "已有相同日期、金額與方式的收款，請確認是否重複", Field: "items[0].amount",
}

func checkReceiptAudits(t *testing.T, tx pgx.Tx, lease string, want int) {
	t.Helper()
	var n int
	err := tx.QueryRow(t.Context(), `SELECT count(*) FROM platform_audit_log
		WHERE action='leasing.receipt.create' AND target_id=$1`, lease).Scan(&n)
	if err != nil || n != want {
		t.Errorf("receipt audits = %d, %v, want %d", n, err, want)
	}
}

func TestLEASE_045_DuplicateConfirmation(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	item := receiptItem{ids[0], 1000, false}
	request := createReceipts(lease, "original", "cash", "2026-01-01", item)
	first, body := postReceipts(t, s, request, 1)
	_, replay := postReceipts(t, s, request, 1)
	if body != replay {
		t.Errorf("replay = %s, want %s", replay, body)
	}

	request.idempotencyKey = "duplicate"
	req, rec := s.send(request)
	wantRoomError(t, rec, 409, possibleDuplicate)
	wantLeaseRefused(t, rec.Body.Bytes())
	loadContract(t).validate(t, req, rec)
	checkStoredReceipts(t, tx, lease, storedReceipt{first[0].ID, "rent", 1000, "cash", "2026-01-01", activeID})
	checkReceiptAudits(t, tx, lease, 1)

	confirmed := receiptRequest(lease, request.idempotencyKey, "cash", "2026-01-01", true, item)
	_, rec = s.send(confirmed)
	if rec.Code != 409 || decodeProblem(t, rec).Code != "platform.idempotency_key_refused" {
		t.Fatalf("confirmation with refused key = %d %s", rec.Code, rec.Body)
	}
	wantLeaseRefused(t, rec.Body.Bytes())
	confirmed.idempotencyKey = "confirmed"
	second, _ := postReceipts(t, s, confirmed, 1)
	if second[0].ID == first[0].ID {
		t.Errorf("confirmation returned original ID %s", first[0].ID)
	}
	checkBalance(t, tx, ids[0], chargeBalance{5800, 2000, 3800, false})
	checkReceiptAudits(t, tx, lease, 2)
}

func TestLEASE_045_DuplicateAcrossPeriods(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	first, _ := postReceipts(t, s, createReceipts(lease, "first", "cash", "2026-01-01", receiptItem{ids[0], 1000, false}), 1)
	other := receiptItem{ids[1], 1000, false}
	_, rec := s.send(createReceipts(lease, "second", "cash", "2026-01-01", other))
	wantRoomError(t, rec, 409, possibleDuplicate)

	// A warning on the second item must also prevent the first from being saved.
	items := []receiptItem{{ids[0], 2000, true}, other}
	batch := createReceipts(lease, "batch", "cash", "2026-01-01", items...)
	batch.actor = asAdmin
	_, rec = s.send(batch)
	want := possibleDuplicate
	want.Field = "items[1].amount"
	wantRoomError(t, rec, 409, want)
	checkStoredReceipts(t, tx, lease, storedReceipt{first[0].ID, "rent", 1000, "cash", "2026-01-01", activeID})
	checkReceiptAudits(t, tx, lease, 1)

	confirmed := receiptRequest(lease, "confirm-batch", "cash", "2026-01-01", true, items...)
	confirmed.actor = asAdmin
	postReceipts(t, s, confirmed, 2)
	checkBalance(t, tx, ids[0], chargeBalance{5800, 3000, 0, true})
	checkBalance(t, tx, ids[1], chargeBalance{5800, 1000, 4800, false})
	checkReceiptAudits(t, tx, lease, 2)
}

func TestLEASE_045_DuplicateNeedsExactMatch(t *testing.T) {
	for _, tc := range []struct {
		name, method, date string
		amount             int
	}{
		{"LEASE-045 different date", "cash", "2026-01-02", 1000},
		{"LEASE-045 different amount", "cash", "2026-01-01", 1001},
		{"LEASE-045 different method", "transfer", "2026-01-01", 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, lease, ids := adjustmentFixture(t)
			postReceipts(t, s, createReceipts(lease, "first", "cash", "2026-01-01", receiptItem{ids[0], 1000, false}), 1)
			postReceipts(t, s, createReceipts(lease, "second", tc.method, tc.date, receiptItem{ids[0], tc.amount, false}), 1)
			received := int64(1000 + tc.amount)
			checkBalance(t, tx, ids[0], chargeBalance{5800, received, 5800 - received, false})
		})
	}
}

func TestLEASE_045_DifferentLease(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	other := addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	charge := addRentCharge(t, tx, other)
	postReceipts(t, s, createReceipts(other, "other", "cash", "2026-01-01", receiptItem{charge, 1000, false}), 1)
	postReceipts(t, s, createReceipts(lease, "same", "cash", "2026-01-01", receiptItem{ids[0], 1000, false}), 1)
	checkBalance(t, tx, ids[0], chargeBalance{5800, 1000, 4800, false})
}

func TestLEASE_045_VoidedReceiptIgnored(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	item := receiptItem{ids[0], 1000, false}
	first, _ := postReceipts(t, s, createReceipts(lease, "first", "cash", "2026-01-01", item), 1)
	_, rec := s.send(voidReceipt(asAdmin, lease, first[0].ID, "誤記"))
	if rec.Code != 200 {
		t.Fatalf("void = %d %s", rec.Code, rec.Body)
	}
	postReceipts(t, s, createReceipts(lease, "again", "cash", "2026-01-01", item), 1)
	checkBalance(t, tx, ids[0], chargeBalance{5800, 1000, 4800, false})
}

func TestLEASE_045_EqualAmountsInOneRequest(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	request := createReceipts(lease, "batch", "cash", "2026-01-01", receiptItem{ids[0], 1000, false}, receiptItem{ids[1], 1000, false})
	postReceipts(t, s, request, 2)
	for _, id := range ids[:2] {
		checkBalance(t, tx, id, chargeBalance{5800, 1000, 4800, false})
	}
}

func TestLEASE_045_ConfirmWithoutDuplicate(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	postReceipts(t, s, receiptRequest(lease, "confirm", "cash", "2026-01-01", true, receiptItem{ids[0], 1000, false}), 1)
	checkBalance(t, tx, ids[0], chargeBalance{5800, 1000, 4800, false})
}

func TestLEASE_045_OtherErrorsSuppressWarning(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	item := receiptItem{ids[0], 1000, false}
	first, _ := postReceipts(t, s, createReceipts(lease, "first", "cash", "2026-01-01", item), 1)
	_, rec := s.send(createReceipts(lease, "invalid", "cash", "2026-01-01", item, receiptItem{ids[1], 5800, true}))
	want := settleNotNeeded
	want.Field = "items[1].settle"
	wantRoomError(t, rec, 422, want)
	checkStoredReceipts(t, tx, lease, storedReceipt{first[0].ID, "rent", 1000, "cash", "2026-01-01", activeID})
	checkReceiptAudits(t, tx, lease, 1)
}
