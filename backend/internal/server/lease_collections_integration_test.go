//go:build integration

package server_test

import (
	"slices"
	"testing"
	"time"

	"stds/backend/internal/apigen"
)

func TestLEASE_043_CollectionHistory(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	user := func(email, name string) string {
		return insertLeaseRow(t, tx, `INSERT INTO platform_user(email,display_name,created_at,updated_at)
    VALUES ($1,$2,now(),now()) RETURNING id`, email, name)
	}
	handler := user("cash@example.test", "經手甲")
	voider := user("void@example.test", "作廢乙")
	adjuster := user("adjust@example.test", "調整丙")
	insertLeaseRow(t, tx, insertAdjustment, ids[0], 5800, 5500, handler, "2025-12-31T01:00:00Z")
	insertLeaseRow(t, tx, insertAdjustment, ids[0], 5500, 5100, adjuster, "2025-12-31T02:00:00Z")
	record := func(id string, amount int, date, at string) string {
		return insertLeaseRow(t, tx, `INSERT INTO leasing_receipt
   (id,charge_id,amount,received_date,method,handled_by,recorded_at)
   VALUES ($1,$2,$3,$4,'transfer',$5,$6) RETURNING id`, id, ids[0], amount, date, handler, at)
	}
	first := record("00000000-0000-4000-8000-000000000001", 500, "2025-12-31", "2026-01-01T04:00:00Z")
	// SQL returns same-day receipts by ascending ID, opposite to the required registration order.
	last := record("00000000-0000-4000-8000-000000000003", 1200, "2026-01-01", "2026-01-01T03:00:00Z")
	middle := record("00000000-0000-4000-8000-000000000002", 900, "2026-01-01", "2026-01-01T02:00:00Z")
	insertLeaseRow(t, tx, `INSERT INTO leasing_receipt_void(receipt_id,voided_by,voided_at,reason)
 VALUES ($1,$2,'2026-01-01T05:00:00Z','重複') RETURNING id`, middle, voider)
	check := func(t *testing.T) {
		got, _ := readDetails(t, s, lease)
		if len(got.Charges) != 3 || len(got.RentCharges) != 2 || len(got.Receipts) != 3 || got.RentTotalAmount != 10900 {
			t.Fatalf("charges or receipts duplicated or lost: %+v", got)
		}
		charge := got.Charges[0]
		if charge.Id.String() != ids[0] || charge.Kind != "rent" || charge.OriginalAmount != 5800 || charge.AmountDue != 5100 ||
			charge.ReceivedAmount != 1700 || charge.OutstandingAmount != 3400 || charge.Status != "overdue" || charge.OverdueDays != 1 ||
			charge.AdjustedByName == nil || *charge.AdjustedByName != "調整丙" || charge.AdjustedAt == nil ||
			!charge.AdjustedAt.Equal(time.Date(2025, 12, 31, 2, 0, 0, 0, time.UTC)) {
			t.Errorf("wrong adjusted charge: %+v", charge)
		}
		blocked := apigen.BlockedAction{Action: "leasing.charge.adjust", Reason: chargeHasReceipts.Message}
		if !slices.Equal(charge.AllowedActions, []string{"leasing.receipt.create"}) || !slices.Equal(charge.BlockedActions, []apigen.BlockedAction{blocked}) {
			t.Errorf("wrong adjustment actions: %+v", charge)
		}
		deposit := got.Charges[2]
		if deposit.Id.String() != ids[2] || deposit.Kind != "deposit" || deposit.OriginalAmount != 9300 ||
			deposit.OutstandingAmount != 9300 || deposit.AdjustedAt != nil || deposit.AdjustedByName != nil ||
			!slices.Equal(deposit.AllowedActions, []string{"leasing.charge.adjust", "leasing.receipt.create"}) || len(deposit.BlockedActions) != 0 {
			t.Errorf("wrong deposit: %+v", deposit)
		}
		for i, id := range []string{last, middle, first} {
			r := got.Receipts[i]
			if r.Id.String() != id || r.ChargeId != charge.Id || r.Method != "transfer" || r.HandlerName != "經手甲" ||
				r.Amount != []int{1200, 900, 500}[i] || r.IsSettlement || r.RecordedAt.UTC().Hour() != []int{3, 2, 4}[i] {
				t.Errorf("receipt %d: %+v", i, r)
			}
			if id == middle {
				if r.VoidedByName == nil || *r.VoidedByName != "作廢乙" || r.VoidedAt == nil ||
					!r.VoidedAt.Equal(time.Date(2026, 1, 1, 5, 0, 0, 0, time.UTC)) || r.Reason == nil || *r.Reason != "重複" || len(r.AllowedActions) != 0 {
					t.Errorf("wrong void: %+v", r)
				}
			} else if r.VoidedAt != nil || r.VoidedByName != nil || r.Reason != nil || !slices.Equal(r.AllowedActions, []string{"leasing.receipt.void"}) {
				t.Errorf("wrong active receipt: %+v", r)
			}
		}
	}
	t.Run("LEASE-043 history", check)
	tag, err := tx.Exec(t.Context(), "UPDATE platform_user SET is_active=false WHERE id IN ($1,$2,$3)", handler, voider, adjuster)
	if err != nil || tag.RowsAffected() != 3 {
		t.Fatalf("disable users: %v %v", tag, err)
	}
	t.Run("LEASE-043 disabled accounts", check)
}

func TestLEASE_040_ViewSettlementCancellation(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	first := insertLeaseRow(t, tx, insertPayment, ids[2], 1000, activeID, false)
	final := insertLeaseRow(t, tx, insertPayment, ids[2], 2000, activeID, true)
	got, _ := readDetails(t, s, lease)
	if got.Charges[2].Status != "settled" || got.Charges[2].OutstandingAmount != 0 || got.Deposit.ReceivedAmount != 3000 {
		t.Fatalf("settled deposit: %+v", got)
	}
	insertLeaseRow(t, tx, insertVoid, first, activeID, "誤收", final)
	got, _ = readDetails(t, s, lease)
	if got.Charges[2].Status != "overdue" || got.Charges[2].OutstandingAmount != 7300 || got.Deposit.ReceivedAmount != 2000 ||
		len(got.Deposit.Receipts) != 1 || len(got.Receipts) != 2 || !slices.ContainsFunc(got.Receipts, func(r apigen.LeaseReceipt) bool {
		return r.Id.String() == final && r.IsSettlement
	}) {
		t.Errorf("canceled settlement: %+v", got)
	}
}

func TestLEASE_039_ViewTwentyYearsOfReceipts(t *testing.T) {
	tx, s, in := receiptFixture(t)
	in.StartDate, in.EndDate = "2026-01-01", "2045-12-31"
	lease := createForDetails(t, s, in, receiptDeposit(0, "", ""))
	_, err := tx.Exec(t.Context(), `INSERT INTO leasing_receipt(charge_id,amount,received_date,method,handled_by,recorded_at)
 SELECT id,amount,'2026-01-01','cash',$1,now() FROM leasing_charge WHERE lease_id=$2`, activeID, lease.Id.String())
	if err != nil {
		t.Fatal(err)
	}
	got, _ := readDetails(t, s, lease.Id.String())
	if len(got.Charges) != 240 || len(got.Receipts) != 240 || !slices.EqualFunc(got.RentCharges, lease.RentCharges, sameRentCharge) {
		t.Fatalf("got %d charges, %d receipts, %d periods", len(got.Charges), len(got.Receipts), len(got.RentCharges))
	}
	counts := map[string]int{}
	for _, r := range got.Receipts {
		counts[r.ChargeId.String()]++
	}
	for i, c := range got.Charges {
		if c.Kind != "rent" || c.StartDate == nil || *c.StartDate != lease.RentCharges[i].StartDate || c.Status != "paid" ||
			c.ReceivedAmount != 5800 || c.OutstandingAmount != 0 || counts[c.Id.String()] != 1 {
			t.Errorf("wrong or duplicate period %d: %+v", i, c)
		}
		delete(counts, c.Id.String())
	}
}
