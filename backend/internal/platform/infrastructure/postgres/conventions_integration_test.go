//go:build integration

package postgres_test

import (
	"testing"
	"time"
)

// ADR 0027 applies to module-prefixed tables and dedicated module schemas.
func TestBusinessTableConventions(t *testing.T) {
	ctx := t.Context()
	tx, err := openPool(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const violations = `
WITH business AS (
    SELECT c.oid, c.oid::regclass::text AS tbl
    FROM pg_class c JOIN pg_namespace n ON c.relnamespace = n.oid
    WHERE c.relkind IN ('r', 'p') AND (n.nspname IN ('leasing', 'billing', 'scrivener')
        OR c.relname ~ '^(leasing|billing|scrivener)_')
), cols AS (
    SELECT tbl, attname AS col, atttypid::regtype AS typ
    FROM business JOIN pg_attribute ON attrelid = oid
    WHERE attnum > 0 AND NOT attisdropped
)
SELECT tbl || ' missing ' || required FROM business CROSS JOIN (VALUES ('source_system'), ('legacy_id')) r(required)
WHERE NOT EXISTS (SELECT FROM cols WHERE cols.tbl = business.tbl AND col = required)
UNION ALL
SELECT tbl || '.' || col || ' has type ' || typ::text FROM cols
WHERE (col ~ '(^|_)date$' AND typ <> 'date'::regtype)
   OR (col ~ '(^|_)at$' AND typ <> 'timestamptz'::regtype)
   OR typ = 'timestamp'::regtype`
	var issues []string
	if err := tx.QueryRow(ctx, "SELECT ARRAY("+violations+")").Scan(&issues); err != nil {
		t.Fatal(err)
	}
	for _, issue := range issues {
		t.Error(issue)
	}

	// Exercise the required timestamp type across a UTC date boundary.
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE utc_probe (stamp timestamptz);
		INSERT INTO utc_probe VALUES ('2026-01-01 01:00:00+08')`)
	if err != nil {
		t.Fatal(err)
	}
	var got time.Time
	if err := tx.QueryRow(ctx, "SELECT stamp AT TIME ZONE 'UTC' FROM utc_probe").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if !got.Equal(time.Date(2025, 12, 31, 17, 0, 0, 0, time.UTC)) {
		t.Errorf("unexpected UTC timestamp %v", got)
	}
}
