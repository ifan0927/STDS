//go:build integration

package server_test

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

const (
	insertPayment = `INSERT INTO leasing_receipt
		(charge_id, amount, received_date, method, handled_by, recorded_at, is_settlement)
		VALUES ($1, $2, '2026-05-01', 'cash', $3, now(), $4) RETURNING id`
	insertVoid = `INSERT INTO leasing_receipt_void
		(receipt_id, voided_by, voided_at, reason, canceled_settlement_id)
		VALUES ($1, $2, now(), $3, $4) RETURNING id`
	insertAdjustment = `INSERT INTO leasing_charge_adjustment
		(charge_id, previous_amount, new_amount, adjusted_by, adjusted_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id::text`
)

func balanceFixture(t *testing.T) (tx pgx.Tx, charge, handler string) {
	t.Helper()
	tx, _ = roomTestServer(t)
	room := addRoom(t, tx, pendingID, "101")
	lease := insertLeaseRow(t, tx, insertLease, room, inactiveID, "2026-05-01", "2027-04-30", "monthly", 5800, 2)
	charge = insertLeaseRow(t, tx, insertCharge, lease, "rent", "2026-05-01", "2026-05-31", 5800)
	return tx, charge, addHandler(t, tx, "handler@example.test")
}

type chargeBalance struct {
	Due, Received, Outstanding int64
	Settled                    bool
}

func checkBalance(t *testing.T, tx pgx.Tx, charge string, want chargeBalance) {
	t.Helper()
	rows, err := tx.Query(t.Context(), `SELECT b.amount_due, b.amount_received, b.amount_outstanding, b.is_settled,
		c.amount FROM leasing_charge_balance b JOIN leasing_charge c ON c.id = b.charge_id
		WHERE b.charge_id = $1`, charge)
	if err != nil {
		t.Fatal(err)
	}
	var original int64
	got, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (chargeBalance, error) {
		var b chargeBalance
		err := row.Scan(&b.Due, &b.Received, &b.Outstanding, &b.Settled, &original)
		return b, err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != want || original != 5800 {
		t.Errorf("balance = %+v, original = %d, want %+v and 5800", got, original, want)
	}
}

func TestLEASE_039_ChargeBalance(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	checkBalance(t, tx, charge, chargeBalance{5800, 0, 5800, false})
	insertLeaseRow(t, tx, insertReceipt, charge, 3000, "cash", handler)
	insertLeaseRow(t, tx, insertReceipt, charge, 2000, "cash", handler)
	checkBalance(t, tx, charge, chargeBalance{5800, 5000, 800, false})
}

func TestLEASE_040_VoidEarlierReceipt(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	first := insertLeaseRow(t, tx, insertPayment, charge, 3000, handler, false)
	second := insertLeaseRow(t, tx, insertPayment, charge, 2000, handler, true)
	checkBalance(t, tx, charge, chargeBalance{5800, 5000, 0, true})
	insertLeaseRow(t, tx, insertVoid, first, handler, "duplicate", second)
	checkBalance(t, tx, charge, chargeBalance{5800, 2000, 3800, false})
	insertLeaseRow(t, tx, insertPayment, charge, 3800, handler, false)
	checkBalance(t, tx, charge, chargeBalance{5800, 5800, 0, false})
}

func TestLEASE_040_VoidSettlement(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	id := insertLeaseRow(t, tx, insertPayment, charge, 5000, handler, true)
	checkBalance(t, tx, charge, chargeBalance{5800, 5000, 0, true})
	insertLeaseRow(t, tx, insertVoid, id, handler, "duplicate", id)
	checkBalance(t, tx, charge, chargeBalance{5800, 0, 5800, false})
}

func TestLEASE_039_AdjustedBalance(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	// The last entry has neither the earliest nor the latest timestamp.
	insertLeaseRow(t, tx, insertAdjustment, charge, 5800, 5500, handler, "2026-05-03 10:00:00+00")
	checkBalance(t, tx, charge, chargeBalance{5500, 0, 5500, false})
	insertLeaseRow(t, tx, insertAdjustment, charge, 5500, 0, handler, "2026-05-01 10:00:00+00")
	checkBalance(t, tx, charge, chargeBalance{0, 0, 0, false})
	insertLeaseRow(t, tx, insertAdjustment, charge, 0, 5800, handler, "2026-05-02 10:00:00+00")
	checkBalance(t, tx, charge, chargeBalance{5800, 0, 5800, false})
}
