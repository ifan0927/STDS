//go:build integration

package server_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestLEASE_040_ReceiptVoidConstraints(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	first := insertLeaseRow(t, tx, insertReceipt, charge, 3000, "cash", handler)
	second := insertLeaseRow(t, tx, insertReceipt, charge, 2000, "cash", handler)
	checkLeaseSQL(t, tx, "unknown receipt", "23503", "leasing_receipt_void_receipt_id_fkey",
		insertVoid, unknownID, handler, "duplicate", nil)
	checkLeaseSQL(t, tx, "unknown user", "23503", "leasing_receipt_void_voided_by_fkey",
		insertVoid, first, unknownID, "duplicate", nil)
	checkLeaseSQL(t, tx, "unknown settlement", "23503", "leasing_receipt_void_canceled_settlement_id_fkey",
		insertVoid, first, handler, "duplicate", unknownID)
	for name, reason := range map[string]string{"empty": "", "spaces": "   ", "201 characters": strings.Repeat("錯", 201)} {
		checkLeaseSQL(t, tx, name, "23514", "leasing_receipt_void_reason_check", insertVoid, first, handler, reason, nil)
	}
	checkLeaseSQL(t, tx, "200 characters", "", "", insertVoid, first, handler, strings.Repeat("錯", 200), nil)
	id := insertLeaseRow(t, tx, insertVoid, first, handler, "錯", nil)
	checkLeaseSQL(t, tx, "void twice", "23505", "leasing_receipt_void_receipt_id_key",
		insertVoid, first, handler, "duplicate", nil)
	checkLeaseSQL(t, tx, "duplicate id", "23505", "leasing_receipt_void_pkey",
		`INSERT INTO leasing_receipt_void (id, receipt_id, voided_by, voided_at, reason)
		 VALUES ($1, $2, $3, now(), 'duplicate')`, id, second, handler)
}

func TestLEASE_039_ChargeAdjustmentConstraints(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	const at = "2026-05-01 10:00:00+00"
	checkLeaseSQL(t, tx, "unknown charge", "23503", "leasing_charge_adjustment_charge_id_fkey",
		insertAdjustment, unknownID, 5800, 5500, handler, at)
	checkLeaseSQL(t, tx, "unknown user", "23503", "leasing_charge_adjustment_adjusted_by_fkey",
		insertAdjustment, charge, 5800, 5500, unknownID, at)
	checkLeaseSQL(t, tx, "negative previous", "23514", "leasing_charge_adjustment_previous_amount_check",
		insertAdjustment, charge, -1, 5500, handler, at)
	checkLeaseSQL(t, tx, "negative new", "23514", "leasing_charge_adjustment_new_amount_check",
		insertAdjustment, charge, 5800, -1, handler, at)
	checkLeaseSQL(t, tx, "unchanged", "23514", "leasing_charge_adjustment_amount_changed_check",
		insertAdjustment, charge, 5800, 5800, handler, at)
	checkLeaseSQL(t, tx, "zero", "", "", insertAdjustment, charge, 5800, 0, handler, at)
	insertLeaseRow(t, tx, insertAdjustment, charge, 5800, 5500, handler, at)
	checkLeaseSQL(t, tx, "duplicate id", "23505", "leasing_charge_adjustment_pkey",
		`INSERT INTO leasing_charge_adjustment (id, charge_id, previous_amount, new_amount, adjusted_by, adjusted_at)
		 OVERRIDING SYSTEM VALUE SELECT id, charge_id, 5500, 0, adjusted_by, now() FROM leasing_charge_adjustment
		 WHERE charge_id = $1`, charge)
}

// PostgreSQL reports the table and column for 23502. Look up the name of
// that column's NOT NULL constraint after rolling back the failed statement.
func checkPaymentNotNull(t *testing.T, tx pgx.Tx, table, column, query string, args ...any) {
	t.Helper()
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, query, args...)
		return err
	})
	var e *pgconn.PgError
	if !errors.As(err, &e) || e.Code != "23502" || e.TableName != table || e.ColumnName != column {
		t.Fatalf("want 23502 for %s.%s, got %v", table, column, err)
	}
	var got string
	err = tx.QueryRow(ctx, `SELECT c.conname FROM pg_constraint c
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey)
		WHERE c.contype = 'n' AND c.conrelid = $1::text::regclass AND a.attname = $2`, table, column).Scan(&got)
	if want := table + "_" + column + "_not_null"; err != nil || got != want {
		t.Errorf("NOT NULL constraint = %q, %v, want %q", got, err, want)
	}
}

func TestLEASE_040_ReceiptSettlementFlag(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	id := insertLeaseRow(t, tx, insertReceipt, charge, 1000, "cash", handler)
	var flag bool
	err := tx.QueryRow(t.Context(), "SELECT is_settlement FROM leasing_receipt WHERE id = $1", id).Scan(&flag)
	if err != nil || flag {
		t.Fatalf("default is_settlement = %t, %v, want false", flag, err)
	}
	checkPaymentNotNull(t, tx, "leasing_receipt", "is_settlement", insertPayment, charge, 1000, handler, nil)
}

func checkPaymentNulls(t *testing.T, tx pgx.Tx, table string, columns, nullable []string, values []any) {
	t.Helper()
	var got []string
	err := tx.QueryRow(t.Context(), `SELECT array_agg(column_name::text ORDER BY column_name)
		FROM information_schema.columns WHERE table_schema = current_schema()
		AND table_name = $1 AND is_nullable = 'YES'`, table).Scan(&got)
	if err != nil || !slices.Equal(got, nullable) {
		t.Fatalf("%s nullable columns = %v, %v, want %v", table, got, err, nullable)
	}
	query := "INSERT INTO " + table + " (" + strings.Join(columns, ", ") +
		") OVERRIDING SYSTEM VALUE VALUES ($1, $2, $3, $4, $5, $6, $7, $8)"
	for i, column := range columns {
		args := slices.Clone(values)
		args[i] = nil
		if slices.Contains(nullable, column) {
			checkLeaseSQL(t, tx, column, "", "", query, args...)
			continue
		}
		t.Run(column, func(t *testing.T) {
			checkPaymentNotNull(t, tx, table, column, query, args...)
		})
	}
}

func TestLEASE_040_ReceiptVoidNulls(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	first := insertLeaseRow(t, tx, insertReceipt, charge, 3000, "cash", handler)
	second := insertLeaseRow(t, tx, insertPayment, charge, 2000, handler, true)
	checkPaymentNulls(t, tx, "leasing_receipt_void",
		[]string{"id", "receipt_id", "voided_by", "voided_at", "reason", "canceled_settlement_id", "source_system", "legacy_id"},
		[]string{"canceled_settlement_id", "legacy_id", "source_system"},
		[]any{unknownID, first, handler, "2026-05-01 10:00:00+00", "duplicate", second, "sample", "42"})
}

func TestLEASE_039_ChargeAdjustmentNulls(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	checkPaymentNulls(t, tx, "leasing_charge_adjustment",
		[]string{"id", "charge_id", "previous_amount", "new_amount", "adjusted_by", "adjusted_at", "source_system", "legacy_id"},
		[]string{"legacy_id", "source_system"},
		[]any{1, charge, 5800, 5500, handler, "2026-05-01 10:00:00+00", "sample", "42"})
}
