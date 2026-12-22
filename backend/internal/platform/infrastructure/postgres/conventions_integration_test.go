//go:build integration

package postgres_test

import "testing"

// ADR 0027 applies to module-prefixed tables and dedicated module schemas.
func TestBusinessTableConventions(t *testing.T) {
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
SELECT tablename || ' has no module prefix' FROM pg_tables
WHERE schemaname = 'public' AND tablename <> 'goose_db_version'
  AND tablename !~ '^(platform|leasing|billing|scrivener)_'
UNION ALL
SELECT tbl || ' missing ' || required FROM business CROSS JOIN (VALUES ('source_system'), ('legacy_id')) r(required)
WHERE NOT EXISTS (SELECT FROM cols WHERE cols.tbl = business.tbl AND col = required)
UNION ALL
SELECT tbl || '.' || col || ' has type ' || typ::text FROM cols
WHERE (col ~ '(^|_)date$') <> (typ = 'date'::regtype)
   OR (col ~ '(^|_)at$') <> (typ = 'timestamptz'::regtype)
   OR typ = 'timestamp'::regtype`
	var issues []string
	if err := openPool(t).QueryRow(t.Context(), "SELECT ARRAY("+violations+")").Scan(&issues); err != nil {
		t.Fatal(err)
	}
	for _, issue := range issues {
		t.Error(issue)
	}
}
