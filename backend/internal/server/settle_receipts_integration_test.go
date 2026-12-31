//go:build integration

package server_test

import (
	"testing"

	"stds/backend/internal/apigen"
)

var settleNotNeeded = apigen.FieldError{Code: "leasing.receipt_settle_not_needed", Message: "此金額已足額，不需要結清", Field: "items[0].settle"}

func TestLEASE_040_SettleAndVoid(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	charge := ids[0]
	first, _ := postReceipts(t, s, createReceipts(lease, "settle", "cash", "2026-01-01", receiptItem{charge, 5000, true}), 1)
	checkBalance(t, tx, charge, chargeBalance{5800, 5000, 0, true})
	_, rec := s.send(createReceipts(lease, "difference", "cash", "2026-01-01", receiptItem{charge, 800, false}))
	wantRoomError(t, rec, 409, nothingOutstanding)
	checkStoredReceipts(t, tx, lease, storedReceipt{first[0].ID, "rent", 5000, "cash", "2026-01-01", activeID})
	_, rec = s.send(voidReceipt(asAdmin, lease, first[0].ID, "誤記"))
	if rec.Code != 200 {
		t.Fatalf("void = %d %s", rec.Code, rec.Body)
	}
	checkBalance(t, tx, charge, chargeBalance{5800, 0, 5800, false})
	postReceipts(t, s, createReceipts(lease, "full", "cash", "2026-01-01", receiptItem{charge, 5800, false}), 1)
	checkBalance(t, tx, charge, chargeBalance{5800, 5800, 0, false})
}

func TestLEASE_040_ResettleAfterVoid(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	charge := ids[0]
	// Voiding the earlier payment cancels the settlement but keeps its receipt.
	first := insertLeaseRow(t, tx, insertPayment, charge, 3000, activeID, false)
	insertLeaseRow(t, tx, insertPayment, charge, 2000, activeID, true)
	_, rec := s.send(voidReceipt(asAdmin, lease, first, "誤記"))
	if rec.Code != 200 {
		t.Fatalf("void = %d %s", rec.Code, rec.Body)
	}
	checkBalance(t, tx, charge, chargeBalance{5800, 2000, 3800, false})
	got, _ := postReceipts(t, s, createReceipts(lease, "resettle", "cash", "2026-01-02", receiptItem{charge, 3500, true}), 1)
	_, rec = s.send(createReceipts(lease, "again", "cash", "2026-01-02", receiptItem{charge, 100, true}))
	wantRoomError(t, rec, 409, nothingOutstanding)
	checkBalance(t, tx, charge, chargeBalance{5800, 5500, 0, true})
	var active []string
	err := tx.QueryRow(t.Context(), `SELECT array_agg(r.id::text) FROM leasing_receipt r
		WHERE r.charge_id=$1 AND r.is_settlement AND NOT EXISTS (
			SELECT FROM leasing_receipt_void v WHERE v.receipt_id=r.id OR v.canceled_settlement_id=r.id)`, charge).Scan(&active)
	if err != nil || len(active) != 1 || active[0] != got[0].ID {
		t.Errorf("active settlements = %v, %v, want only %s", active, err, got[0].ID)
	}
}

func TestLEASE_040_SettlementAtOutstandingAmount(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	postReceipts(t, s, createReceipts(lease, "partial", "cash", "2026-01-01", receiptItem{ids[0], 3000, false}), 1)
	req, rec := s.send(createReceipts(lease, "remainder", "cash", "2026-01-01", receiptItem{ids[0], 2800, true}))
	wantRoomError(t, rec, 422, settleNotNeeded)
	loadContract(t).validate(t, req, rec)
	checkBalance(t, tx, ids[0], chargeBalance{5800, 3000, 2800, false})
}
