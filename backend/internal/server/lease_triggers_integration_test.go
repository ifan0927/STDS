//go:build integration

package server_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Compare every column and the full set of rows, including the row IDs.
func leaseSnapshot(t *testing.T, tx pgx.Tx, table string) string {
	t.Helper()
	var data string
	query := "SELECT COALESCE(jsonb_agg(r ORDER BY id), '[]')::text FROM " + table + " r"
	if err := tx.QueryRow(t.Context(), query).Scan(&data); err != nil {
		t.Fatal(err)
	}
	return data
}

func checkLeaseTrigger(t *testing.T, tx pgx.Tx, table, trigger string, updates map[string]string, operations ...string) {
	t.Helper()
	var columns []string
	err := tx.QueryRow(t.Context(), `SELECT array_agg(attname::text ORDER BY attname)
		FROM pg_attribute WHERE attrelid = $1::text::regclass AND attnum > 0 AND NOT attisdropped`, table).Scan(&columns)
	if err != nil {
		t.Fatal(err)
	}
	if tested := slices.Sorted(maps.Keys(updates)); !slices.Equal(columns, tested) {
		t.Fatalf("%s columns = %v, update cases = %v", table, columns, tested)
	}
	before := leaseSnapshot(t, tx, table)
	if before == "[]" {
		t.Fatal("missing trigger fixture")
	}
	check := func(name, query string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			sp, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = sp.Rollback(ctx) }()
			// The inner savepoint recovers from a rejected statement. If it
			// succeeds, compare the data before the outer rollback can hide it.
			err = pgx.BeginFunc(ctx, sp, func(attempt pgx.Tx) error {
				_, err := attempt.Exec(ctx, query)
				return err
			})
			wantLeaseError(t, err, "P0001", trigger)
			if after := leaseSnapshot(t, sp, table); after != before {
				t.Errorf("%s changed: before %s, after %s", table, before, after)
			}
		})
	}
	for _, col := range columns {
		check("update "+col, "UPDATE "+table+" SET "+col+" = "+updates[col])
	}
	for _, op := range operations {
		if op == "TRUNCATE" && table == "leasing_receipt" {
			// Include the referencing table, but fire the receipt trigger first.
			check(op, "TRUNCATE leasing_receipt, leasing_receipt_void")
			continue
		}
		check(op, op+" "+table)
	}
}

func TestLEASE_031_ReceiptAppendOnly(t *testing.T) {
	tx, _ := roomTestServer(t)
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	charge := addRentCharge(t, tx, lease)
	insertLeaseRow(t, tx, insertCharge, lease, "deposit", nil, nil, 16000)
	handler := addHandler(t, tx, "handler@example.test")
	addHandler(t, tx, "other@example.test")
	insertLeaseRow(t, tx, insertReceipt, charge, 8000, "cash", handler)
	checkLeaseTrigger(t, tx, "leasing_receipt", "leasing_receipt_append_only", map[string]string{
		"id":            "gen_random_uuid()",
		"charge_id":     "(SELECT id FROM leasing_charge WHERE kind = 'deposit')",
		"amount":        "7999",
		"received_date": "received_date + 1",
		"method":        "'transfer'",
		"handled_by":    "(SELECT id FROM platform_user WHERE email = 'other@example.test')",
		"recorded_at":   "recorded_at + interval '1 minute'",
		"is_settlement": "true",
		"source_system": "'sample'",
		"legacy_id":     "'42'",
	}, "DELETE FROM", "TRUNCATE")
}

func TestLEASE_031_ChargeNoUpdate(t *testing.T) {
	tx, _ := roomTestServer(t)
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	// Even an unpaid charge must be immutable until adjustments exist (ADR 0040).
	addRentCharge(t, tx, lease)
	checkLeaseTrigger(t, tx, "leasing_charge", "leasing_charge_no_update", map[string]string{
		"id":                      "gen_random_uuid()",
		"lease_id":                "(SELECT id FROM leasing_lease WHERE id <> leasing_charge.lease_id)",
		"kind":                    "'deposit'",
		"period_start_date":       "period_start_date + 1",
		"period_end_date":         "period_end_date - 1",
		"due_date":                "due_date + 1",
		"amount":                  "7999",
		"cycle":                   "'quarterly'",
		"monthly_rent":            "8100",
		"billing_half_months":     "1",
		"full_period_start_date":  "full_period_start_date - 1",
		"superseded_by_change_id": "NULL",
		"source_system":           "'sample'",
		"legacy_id":               "'42'",
	})
}

func TestLEASE_040_ReceiptVoidAppendOnly(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	addHandler(t, tx, "other@example.test")
	first := insertLeaseRow(t, tx, insertPayment, charge, 3000, handler, false)
	second := insertLeaseRow(t, tx, insertPayment, charge, 2000, handler, true)
	insertLeaseRow(t, tx, insertVoid, first, handler, "duplicate", second)
	checkLeaseTrigger(t, tx, "leasing_receipt_void", "leasing_receipt_void_append_only", map[string]string{
		"id":                     "gen_random_uuid()",
		"receipt_id":             "canceled_settlement_id",
		"voided_by":              "(SELECT id FROM platform_user WHERE email = 'other@example.test')",
		"voided_at":              "voided_at + interval '1 minute'",
		"reason":                 "'wrong amount'",
		"canceled_settlement_id": "NULL",
		"source_system":          "'sample'",
		"legacy_id":              "'42'",
	}, "DELETE FROM", "TRUNCATE")
}

func TestLEASE_039_ChargeAdjustmentAppendOnly(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	addHandler(t, tx, "other@example.test")
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	insertLeaseRow(t, tx, insertCharge, lease, "deposit", nil, nil, 16000)
	insertLeaseRow(t, tx, insertAdjustment, charge, 5800, 5500, handler, "2026-05-01 10:00:00+00")
	checkLeaseTrigger(t, tx, "leasing_charge_adjustment", "leasing_charge_adjustment_append_only", map[string]string{
		"id":              "DEFAULT",
		"charge_id":       "(SELECT id FROM leasing_charge WHERE kind = 'deposit')",
		"previous_amount": "5900",
		"new_amount":      "0",
		"adjusted_by":     "(SELECT id FROM platform_user WHERE email = 'other@example.test')",
		"adjusted_at":     "adjusted_at + interval '1 minute'",
		"source_system":   "'sample'",
		"legacy_id":       "'42'",
	}, "DELETE FROM", "TRUNCATE")
}
