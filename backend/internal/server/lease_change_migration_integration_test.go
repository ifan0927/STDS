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

func TestLEASE_030_LeaseChangeMigrationRoundTrip(t *testing.T) {
	// Migrate a disposable database without rolling back the shared schema.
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
	if _, err := provider.UpTo(ctx, 20261230000001); err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `WITH party AS (
		INSERT INTO leasing_party(category, name) VALUES ('person', 'Sample') RETURNING id
	), property AS (
		INSERT INTO leasing_property(name, address, landlord_id) SELECT 'River', 'Park', id FROM party RETURNING id
	), room AS (
		INSERT INTO leasing_room(property_id, number, type) SELECT id, '101', 'suite' FROM property RETURNING id
	), leases AS (
		INSERT INTO leasing_lease(room_id, tenant_id, start_date, end_date, cycle, monthly_rent, billing_half_months)
		SELECT room.id, party.id, start_date, end_date, cycle, rent, halves FROM room, party,
			(VALUES (date '2026-01-01', date '2026-02-28', 'monthly', 5800, 2),
				(date '2026-03-01', date '2026-08-31', 'quarterly', 8000, 5))
			v(start_date, end_date, cycle, rent, halves)
		RETURNING id, cycle
	), charges AS (
		INSERT INTO leasing_charge(lease_id, kind, period_start_date, period_end_date, due_date, amount, source_system, legacy_id)
		SELECT l.id, v.kind, v.start_date, v.end_date, coalesce(v.start_date, date '2026-01-01'), v.amount, 'sample', v.legacy_id
		FROM leases l JOIN (VALUES
			('monthly', 'rent', date '2026-01-01', date '2026-01-31', 5800, '1'),
			('monthly', 'rent', date '2026-02-01', date '2026-02-28', 5800, '2'),
			('monthly', 'deposit', NULL, NULL, 11600, '3'),
			('quarterly', 'rent', date '2026-03-01', date '2026-05-31', 20000, '4'),
			('quarterly', 'rent', date '2026-06-01', date '2026-08-31', 20000, '5')
		) v(cycle, kind, start_date, end_date, amount, legacy_id) ON l.cycle=v.cycle
		RETURNING id, legacy_id
	), handler AS (
		INSERT INTO platform_user(email, created_at, updated_at) VALUES ('handler@example.test', now(), now()) RETURNING id
	)
	INSERT INTO leasing_receipt(charge_id, amount, received_date, method, handled_by, recorded_at)
	SELECT charges.id, 3000, '2026-01-01', 'cash', handler.id, now()
	FROM charges, handler WHERE charges.legacy_id='1'`)
	if err != nil {
		t.Fatal(err)
	}

	// Derive expected values from the pre-migration leases. Compare whole rows
	// so a change to the source data cannot make an incorrect backfill pass.
	snapshot := func(chargeRow string) string {
		t.Helper()
		var data string
		var leases, charges, receipts int
		err := db.QueryRowContext(ctx, `SELECT jsonb_build_array(
			(SELECT jsonb_agg(l ORDER BY id) FROM leasing_lease l),
			(SELECT jsonb_agg(`+chargeRow+` ORDER BY c.id)
				FROM leasing_charge c JOIN leasing_lease l ON l.id=c.lease_id),
			(SELECT jsonb_agg(r ORDER BY id) FROM leasing_receipt r),
			(SELECT jsonb_agg(b ORDER BY charge_id) FROM leasing_charge_balance b)
		)::text, (SELECT count(*) FROM leasing_lease), (SELECT count(*) FROM leasing_charge),
			(SELECT count(*) FROM leasing_receipt)`).Scan(&data, &leases, &charges, &receipts)
		if err != nil || leases != 2 || charges != 5 || receipts != 1 {
			t.Fatalf("leases=%d, charges=%d, receipts=%d, err=%v", leases, charges, receipts, err)
		}
		return data
	}
	before := snapshot("to_jsonb(c)")
	want := snapshot(`to_jsonb(c) || jsonb_build_object(
		'cycle', CASE WHEN c.kind='rent' THEN l.cycle END,
		'monthly_rent', CASE WHEN c.kind='rent' THEN l.monthly_rent END,
		'billing_half_months', CASE WHEN c.kind='rent' THEN l.billing_half_months END,
		'full_period_start_date', c.period_start_date,
		'superseded_by_change_id', NULL)`)
	upgrade := func() {
		t.Helper()
		if _, err := provider.UpTo(ctx, 20261230000002); err != nil {
			t.Fatalf("upgrade to lease changes: %v", err)
		}
		if got := snapshot("to_jsonb(c)"); got != want {
			t.Fatalf("after upgrade: got %s, want %s", got, want)
		}
	}
	upgrade()
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if got := snapshot("to_jsonb(c)"); got != before {
		t.Fatalf("after downgrade: got %s, want %s", got, before)
	}
	upgrade()
}
