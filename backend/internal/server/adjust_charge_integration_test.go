//go:build integration

package server_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

// Two full monthly charges followed by the unpaid deposit.
func adjustmentFixture(t *testing.T) (pgx.Tx, contractServer, string, []string) {
	t.Helper()
	tx, s, in := receiptFixture(t)
	in.StartDate, in.EndDate = "2026-01-01", "2026-02-28"
	lease := createForDetails(t, s, in, receiptDeposit(9300, "", "")).Id.String()
	var ids []string
	err := tx.QueryRow(t.Context(), `SELECT array_agg(id::text ORDER BY period_start_date NULLS LAST)
		FROM leasing_charge WHERE lease_id=$1`, lease).Scan(&ids)
	if err != nil || len(ids) != 3 {
		t.Fatalf("charge IDs = %v, %v", ids, err)
	}
	return tx, s, lease, ids
}

var chargeHasReceipts = apigen.FieldError{Code: "leasing.charge_has_receipts", Message: "此款項已有收款，請先作廢收款紀錄"}

func TestLEASE_042_ChargeNotFound(t *testing.T) {
	tx, s, lease, _ := adjustmentFixture(t)
	other := addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	otherCharge := addRentCharge(t, tx, other)
	for _, charge := range []string{unknownID, otherCharge} {
		req, rec := s.send(adjustCharge(asStaff, lease, charge, 5500))
		wantVoidProblem(t, rec, 404, apigen.FieldError{Code: "leasing.charge_not_found", Message: "找不到此收款項目"})
		loadContract(t).validate(t, req, rec)
	}
	var adjustments int
	if err := tx.QueryRow(t.Context(), "SELECT count(*) FROM leasing_charge_adjustment WHERE charge_id=$1", otherCharge).Scan(&adjustments); err != nil || adjustments != 0 {
		t.Errorf("adjustments on another lease = %d, %v", adjustments, err)
	}
}

func TestLEASE_042_ChargeHasReceipts(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	first := insertLeaseRow(t, tx, insertReceipt, ids[0], 1000, "cash", activeID)
	insertLeaseRow(t, tx, insertReceipt, ids[0], 2000, "cash", activeID)
	insertLeaseRow(t, tx, insertVoid, first, adminID, "誤記", nil)
	req, rec := s.send(adjustCharge(asAdmin, lease, ids[0], 5500))
	wantVoidProblem(t, rec, 409, chargeHasReceipts)
	loadContract(t).validate(t, req, rec)
	checkBalance(t, tx, ids[0], chargeBalance{5800, 2000, 3800, false})
}

func TestLEASE_042_ChargeAmountUnchanged(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	insertLeaseRow(t, tx, insertAdjustment, ids[0], 5800, 5500, activeID, "2026-01-01 10:00:00+00")
	req, rec := s.send(adjustCharge(asStaff, lease, ids[0], 5500))
	wantRoomError(t, rec, 422, apigen.FieldError{Code: "leasing.charge_amount_unchanged", Message: "應繳金額沒有變更", Field: "amount"})
	loadContract(t).validate(t, req, rec)
}

func TestLEASE_042_AdjustmentHistory(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	charge := ids[0]
	snapshot := func() string {
		t.Helper()
		var row string
		if err := tx.QueryRow(t.Context(), "SELECT to_jsonb(c)::text FROM leasing_charge c WHERE id=$1", charge).Scan(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	before := snapshot()
	now := time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC)
	for _, step := range []struct {
		actor, name string
		amount      int
	}{
		{asStaff, "員工", 5500},
		{asAdmin, "管理員", 0},
		{asStaff, "員工", 5800},
	} {
		req, rec := s.send(adjustCharge(step.actor, lease, charge, step.amount))
		loadContract(t).validate(t, req, rec)
		var got struct {
			ChargeID, AdjustedByName  string
			OriginalAmount, AmountDue int
			AdjustedAt                time.Time
			AllowedActions            []string
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.ChargeID != charge ||
			got.OriginalAmount != 5800 || got.AmountDue != step.amount || got.AdjustedByName != step.name ||
			!got.AdjustedAt.Equal(now) || got.AllowedActions == nil || len(got.AllowedActions) != 0 {
			t.Fatalf("adjust to %d = %d %s", step.amount, rec.Code, rec.Body)
		}
		details, body := readDetails(t, s, lease)
		if len(details.RentCharges) != 2 || details.RentCharges[0].AmountDue != step.amount ||
			details.RentCharges[1].AmountDue != 5800 || details.RentTotalAmount != step.amount+5800 || details.AmountDue != 5800 {
			t.Errorf("wrong lease after adjustment to %d: %s", step.amount, body)
		}
		if after := snapshot(); after != before {
			t.Errorf("charge changed from %s to %s", before, after)
		}
	}
	type adjustment struct {
		Previous, Amount int
		Actor            string
		At               time.Time
	}
	rows, err := tx.Query(t.Context(), `SELECT previous_amount, new_amount, adjusted_by, adjusted_at AT TIME ZONE 'UTC'
		FROM leasing_charge_adjustment WHERE charge_id=$1 ORDER BY id`, charge)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[adjustment])
	want := []adjustment{{5800, 5500, activeID, now}, {5500, 0, adminID, now}, {0, 5800, activeID, now}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("adjustments = %+v, %v, want %+v", got, err, want)
	}
	var staff, admin, total int
	err = tx.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE actor_id=$2), count(*) FILTER (WHERE actor_id=$3), count(*)
		FROM platform_audit_log WHERE action='leasing.charge.adjust' AND target_type='charge' AND target_id=$1`,
		charge, activeID, adminID).Scan(&staff, &admin, &total)
	if err != nil || staff != 2 || admin != 1 || total != 3 {
		t.Errorf("charge audits: staff=%d admin=%d total=%d, %v", staff, admin, total, err)
	}
}

func TestLEASE_042_ZeroDepositAndRent(t *testing.T) {
	_, s, lease, ids := adjustmentFixture(t)
	_, rec := s.send(adjustCharge(asStaff, lease, ids[2], 0))
	if rec.Code != 200 {
		t.Fatalf("adjust deposit = %d %s", rec.Code, rec.Body)
	}
	deposit, _ := readDetails(t, s, lease)
	if deposit.Deposit.Amount != 0 || deposit.RentTotalAmount != 11600 {
		t.Errorf("deposit = %d, rent = %d, want 0 and 11600", deposit.Deposit.Amount, deposit.RentTotalAmount)
	}
	for _, charge := range ids[:2] {
		_, rec := s.send(adjustCharge(asStaff, lease, charge, 0))
		if rec.Code != 200 {
			t.Fatalf("adjust %s = %d %s", charge, rec.Code, rec.Body)
		}
	}
	got, body := readDetails(t, s, lease)
	if got.Deposit.Amount != 0 || got.RentTotalAmount != 0 || got.AmountDue != 5800 ||
		len(got.RentCharges) != 2 || got.RentCharges[0].AmountDue != 0 || got.RentCharges[1].AmountDue != 0 {
		t.Errorf("wrong zeroed amounts: %s", body)
	}
}

func TestLEASE_042_AdjustAfterVoids(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	for _, amount := range []int{1000, 2000} {
		receipt := insertLeaseRow(t, tx, insertReceipt, ids[0], amount, "cash", activeID)
		_, rec := s.send(voidReceipt(asAdmin, lease, receipt, "誤記"))
		if rec.Code != 200 {
			t.Fatalf("void = %d %s", rec.Code, rec.Body)
		}
	}
	_, rec := s.send(adjustCharge(asStaff, lease, ids[0], 5500))
	if rec.Code != 200 {
		t.Fatalf("adjust after voids = %d %s", rec.Code, rec.Body)
	}
	checkBalance(t, tx, ids[0], chargeBalance{5500, 0, 5500, false})
}
