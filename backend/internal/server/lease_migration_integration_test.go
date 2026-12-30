//go:build integration

package server_test

import (
	"crypto/rand"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestLEASE_031_LeaseMigrationRoundTrip(t *testing.T) {
	// Never roll back the shared database used by other integration tests.
	ctx, pool := t.Context(), openDB(t)
	cfg := pool.Config().ConnConfig.Copy()
	cfg.Database = "lease_test_" + rand.Text()[:20]
	name := pgx.Identifier{cfg.Database}.Sanitize()
	if _, err := pool.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(ctx, "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	}()
	db := stdlib.OpenDB(*cfg)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	tableCount := func() int {
		t.Helper()
		var count int
		err := db.QueryRowContext(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public'
			AND tablename IN ('leasing_lease', 'leasing_charge', 'leasing_receipt')`).Scan(&count)
		if err != nil {
			t.Fatal(err)
		}
		return count
	}
	// Stop at the migration introducing the tables, even as later ones are added.
	for tableCount() == 0 {
		if _, err := provider.UpByOne(ctx); err != nil {
			t.Fatalf("up to lease tables: %v", err)
		}
	}
	if n := tableCount(); n != 3 {
		t.Fatalf("after up: got %d lease tables, want 3", n)
	}
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if n := tableCount(); n != 0 {
		t.Fatalf("after down: got %d lease tables, want 0", n)
	}
	if _, err := provider.UpByOne(ctx); err != nil {
		t.Fatal(err)
	}
	if n := tableCount(); n != 3 {
		t.Fatalf("after second up: got %d lease tables, want 3", n)
	}
}

func TestLEASE_040_ReceiptMigrationRoundTrip(t *testing.T) {
	// Never roll back the shared database used by other integration tests.
	ctx, pool := t.Context(), openDB(t)
	cfg := pool.Config().ConnConfig.Copy()
	cfg.Database = "lease_test_" + rand.Text()[:20]
	name := pgx.Identifier{cfg.Database}.Sanitize()
	if _, err := pool.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(ctx, "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	}()
	db := stdlib.OpenDB(*cfg)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 20261228000001); err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `WITH party AS (
		INSERT INTO leasing_party(category, name) VALUES ('person', 'Sample') RETURNING id
	), property AS (
		INSERT INTO leasing_property(name, address, landlord_id) SELECT 'River', 'Park', id FROM party RETURNING id
	), room AS (
		INSERT INTO leasing_room(property_id, number, type) SELECT id, '101', 'suite' FROM property RETURNING id
	), lease AS (
		INSERT INTO leasing_lease(room_id, tenant_id, start_date, end_date, cycle, monthly_rent, billing_half_months)
		SELECT room.id, party.id, '2026-05-01', '2027-04-30', 'monthly', 5800, 2 FROM room, party RETURNING id
	), charge AS (
		INSERT INTO leasing_charge(lease_id, kind, due_date, amount)
		SELECT id, 'deposit', '2026-05-01', 5800 FROM lease RETURNING id
	), handler AS (
		INSERT INTO platform_user(email, created_at, updated_at) VALUES ('handler@example.test', now(), now()) RETURNING id
	)
	INSERT INTO leasing_receipt(charge_id, amount, received_date, method, handled_by, recorded_at, source_system, legacy_id)
	SELECT charge.id, amount, '2026-05-01', method, handler.id, now(), 'sample', legacy_id
	FROM charge, handler, (VALUES (3000, 'cash', '42'), (2000, 'transfer', '43')) r(amount, method, legacy_id)`)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func(up bool) string {
		t.Helper()
		var receipts string
		var count int
		var flagsOK bool
		err := db.QueryRowContext(ctx, `SELECT jsonb_agg(to_jsonb(r) - 'is_settlement' ORDER BY id)::text,
			count(*), bool_and(CASE WHEN $1 THEN to_jsonb(r) @> '{"is_settlement":false}'
			ELSE NOT (to_jsonb(r) ? 'is_settlement') END) FROM leasing_receipt r`, up).Scan(&receipts, &count, &flagsOK)
		if err != nil || count != 2 || !flagsOK {
			t.Fatalf("up=%t: receipts=%d, settlement flags correct=%t, err=%v", up, count, flagsOK, err)
		}
		return receipts
	}
	before := snapshot(false)
	check := func(up bool) {
		t.Helper()
		var tables, views int
		err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE relkind = 'r'
			AND relname IN ('leasing_receipt_void', 'leasing_charge_adjustment')),
			count(*) FILTER (WHERE relkind = 'v' AND relname = 'leasing_charge_balance')
			FROM pg_class WHERE relnamespace = 'public'::regnamespace`).Scan(&tables, &views)
		if err != nil || (up && (tables != 2 || views != 1)) || (!up && (tables != 0 || views != 0)) {
			t.Fatalf("up=%t: tables=%d, views=%d, err=%v", up, tables, views, err)
		}
		if after := snapshot(up); after != before {
			t.Fatalf("receipts changed: before %s, after %s", before, after)
		}
	}
	if _, err := provider.UpByOne(ctx); err != nil {
		t.Fatalf("up to receipt changes: %v", err)
	}
	check(true)
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	check(false)
	if _, err := provider.UpByOne(ctx); err != nil {
		t.Fatal(err)
	}
	check(true)
}
