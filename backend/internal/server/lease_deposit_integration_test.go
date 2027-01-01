//go:build integration

package server_test

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
)

func checkStoredDeposits(t *testing.T, tx pgx.Tx, id string, want ...leaseDeposit) {
	t.Helper()
	rows, err := tx.Query(t.Context(), `SELECT amount, due_date::text FROM leasing_charge
		WHERE lease_id = $1 AND kind = 'deposit'`, id)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[leaseDeposit])
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("stored deposits = %+v, %v, want %+v", got, err, want)
	}
}

func TestLEASE_035_DepositAndReplay(t *testing.T) {
	tx, s, in := leaseFixture(t)
	in.StartDate = "2026-01-07"
	want := leaseDeposit{Amount: 11600, DueDate: in.StartDate}
	first := postLeaseWithDeposit(t, s, in, asStaff, in.RoomID, want.Amount)
	checkStoredDeposits(t, tx, first.ID, want)
	checkLeaseCounts(t, tx, in.RoomID, 1, 4)

	again := postLeaseWithDeposit(t, s, in, asStaff, in.RoomID, want.Amount)
	if again.ID != first.ID || again.Deposit != first.Deposit {
		t.Errorf("replay = %+v, want lease %s with %+v", again, first.ID, first.Deposit)
	}
	checkStoredDeposits(t, tx, first.ID, want)
	checkLeaseCounts(t, tx, in.RoomID, 1, 4)
}

func TestLEASE_035_ZeroDeposit(t *testing.T) {
	tx, s, in := leaseFixture(t)
	got := postLeaseWithDeposit(t, s, in, asStaff, in.RoomID, 0)
	checkStoredDeposits(t, tx, got.ID)
	checkLeaseCounts(t, tx, in.RoomID, 1, 3)
}

func TestLEASE_035_DepositFailureRollsBack(t *testing.T) {
	tx, s, in := leaseFixture(t)
	ctx := t.Context()
	before := leaseAuditStart(t, tx)
	if _, err := tx.Exec(ctx, `ALTER TABLE leasing_charge ADD CONSTRAINT reject_deposit
		CHECK (kind <> 'deposit') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	req, rec := s.send(in.requestWithDeposit(asStaff, in.RoomID, map[string]any{"amount": 11600}))
	loadContract(t).validate(t, req, rec)
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Fatalf("deposit insert failure = %d %s, want internal error", rec.Code, rec.Body)
	}
	// Counts include both rent and deposit charges for every lease in this room.
	checkLeaseCounts(t, tx, in.RoomID, 0, 0)
	var audits int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM platform_audit_log WHERE id > $1", before).Scan(&audits); err != nil || audits != 0 {
		t.Errorf("audits = %d, %v, want none", audits, err)
	}
	if _, err := tx.Exec(ctx, "ALTER TABLE leasing_charge DROP CONSTRAINT reject_deposit"); err != nil {
		t.Fatal(err)
	}
	got := postLeaseWithDeposit(t, s, in, asStaff, in.RoomID, 11600)
	checkStoredDeposits(t, tx, got.ID, leaseDeposit{Amount: 11600, DueDate: in.StartDate})
	checkLeaseCounts(t, tx, in.RoomID, 1, 4)
}

func TestLEASE_035_LeaseNullableColumns(t *testing.T) {
	tx, _ := roomTestServer(t)
	rows, err := tx.Query(t.Context(), `SELECT table_name || '.' || column_name
		FROM information_schema.columns
		WHERE table_schema = current_schema() AND is_nullable = 'YES'
			AND table_name IN ('leasing_lease', 'leasing_lease_change', 'leasing_charge', 'leasing_receipt')`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{
		"leasing_charge.billing_half_months",
		"leasing_charge.cycle",
		"leasing_charge.full_period_start_date",
		"leasing_charge.legacy_id",
		"leasing_charge.monthly_rent",
		"leasing_charge.period_end_date",
		"leasing_charge.period_start_date",
		"leasing_charge.source_system",
		"leasing_charge.superseded_by_change_id",
		"leasing_lease.legacy_id",
		"leasing_lease.source_system",
		"leasing_lease.void_reason",
		"leasing_lease.voided_at",
		"leasing_lease.voided_by",
		"leasing_lease_change.legacy_id",
		"leasing_lease_change.source_system",
		"leasing_receipt.legacy_id",
		"leasing_receipt.source_system",
	}
	if !slices.Equal(got, want) {
		t.Errorf("nullable columns = %v, want %v", got, want)
	}
}
