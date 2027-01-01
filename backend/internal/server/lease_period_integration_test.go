//go:build integration

package server_test

import (
	"testing"

	"stds/backend/internal/apigen"
)

const insertMonthlyPeriod = `INSERT INTO leasing_charge
	(lease_id, kind, period_start_date, period_end_date, due_date, amount,
	 cycle, monthly_rent, billing_half_months, full_period_start_date)
	VALUES ($1, 'rent', $2, $3, $2, 5800, 'monthly', 5800, 2, $2) RETURNING id`

func TestLEASE_030_MixedPeriodsAndDepositLast(t *testing.T) {
	tx, s, in := receiptFixture(t)
	lease := insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-04-01", "2026-07-31", "quarterly", 6000, 6)
	// Insert in reverse order so neither insertion order nor lease terms suffice.
	deposit := insertLeaseRow(t, tx, insertCharge, lease, "deposit", nil, nil, 11600)
	quarter := insertLeaseRow(t, tx, insertCharge, lease, "rent", "2026-05-01", "2026-07-31", 18000)
	month := insertLeaseRow(t, tx, insertMonthlyPeriod, lease, "2026-04-01", "2026-04-30")
	for _, id := range []string{deposit, quarter, month} {
		insertLeaseRow(t, tx, insertReceipt, id, 1000, "cash", activeID)
	}

	got, body := readDetails(t, s, lease)
	if got.Cycle != "quarterly" || got.MonthlyRent != 6000 || len(got.Charges) != 3 || len(got.Receipts) != 3 {
		t.Fatalf("unexpected lease terms or collection counts: %s", body)
	}
	for i, want := range []struct {
		id, start, end string
		cycle          apigen.RentCycle
		rent           int
	}{
		{month, "2026-04-01", "2026-04-30", "monthly", 5800},
		{quarter, "2026-05-01", "2026-07-31", "quarterly", 6000},
	} {
		c := got.Charges[i]
		if c.Id.String() != want.id || c.Kind != "rent" || c.Cycle == nil || *c.Cycle != want.cycle ||
			c.MonthlyRent == nil || *c.MonthlyRent != want.rent {
			t.Errorf("charges[%d] does not match %+v: %s", i, want, body)
		}
		checkRentReceiptPeriod(t, got.Receipts, want.id, want.cycle, want.start, want.end)
	}
	if c := got.Charges[2]; c.Id.String() != deposit || c.Kind != "deposit" || c.Cycle != nil || c.MonthlyRent != nil {
		t.Errorf("last charge must be the deposit without rent terms: %s", body)
	}
	r := receiptByCharge(t, got.Receipts, deposit)
	if r.Kind != "deposit" || r.Cycle != nil || r.StartDate != nil || r.EndDate != nil {
		t.Errorf("deposit receipt has wrong kind or period: %+v", r)
	}
}

func TestLEASE_041_VoidedReceiptKeepsSupersededPeriod(t *testing.T) {
	tx, s, in := receiptFixture(t)
	lease := insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-05-01", "2026-07-31", "quarterly", 6000, 6)
	old := insertLeaseRow(t, tx, insertMonthlyPeriod, lease, "2026-05-01", "2026-05-31")
	receipt := insertLeaseRow(t, tx, insertReceipt, old, 2900, "cash", activeID)
	insertLeaseRow(t, tx, insertVoid, receipt, adminID, "誤收", nil)
	change := insertLeaseRow(t, tx, insertLeaseChange, old, "rent", adminID)
	supersedeCharge(t, tx, old, change)
	replacement := insertLeaseRow(t, tx, insertCharge, lease, "rent", "2026-05-01", "2026-07-31", 18000)

	got, body := readDetails(t, s, lease)
	if len(got.Charges) != 1 || got.Charges[0].Id.String() != replacement ||
		len(got.RentCharges) != 1 || got.RentCharges[0].EndDate.String() != "2026-07-31" {
		t.Errorf("expected only the replacement period: %s", body)
	}
	if len(got.Receipts) != 1 {
		t.Fatalf("expected one voided receipt: %s", body)
	}
	r := checkRentReceiptPeriod(t, got.Receipts, old, "monthly", "2026-05-01", "2026-05-31")
	if r.Id.String() != receipt || r.Amount != 2900 || r.VoidedAt == nil || r.Reason == nil || *r.Reason != "誤收" {
		t.Errorf("lost original receipt or void: %s", body)
	}
}

func receiptByCharge(t *testing.T, receipts []apigen.LeaseReceipt, id string) apigen.LeaseReceipt {
	t.Helper()
	for _, r := range receipts {
		if r.ChargeId.String() == id {
			return r
		}
	}
	t.Fatalf("no receipt for charge %s: %+v", id, receipts)
	return apigen.LeaseReceipt{}
}

func checkRentReceiptPeriod(t *testing.T, receipts []apigen.LeaseReceipt, id string, cycle apigen.RentCycle, start, end string) apigen.LeaseReceipt {
	t.Helper()
	r := receiptByCharge(t, receipts, id)
	if r.Kind != "rent" || r.Cycle == nil || *r.Cycle != cycle ||
		r.StartDate == nil || r.StartDate.String() != start || r.EndDate == nil || r.EndDate.String() != end {
		t.Errorf("receipt for %s: %+v, want rent %s %s to %s", id, r, cycle, start, end)
	}
	return r
}
