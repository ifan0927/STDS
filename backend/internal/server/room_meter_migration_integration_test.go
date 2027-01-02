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

func TestLEASE_051_RoomMeterMigrationRoundTrip(t *testing.T) {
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
	if _, err := provider.UpTo(ctx, 20270101000001); err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `WITH party AS (
		INSERT INTO leasing_party(category, name) VALUES ('person', 'Sample') RETURNING id
	), property AS (
		INSERT INTO leasing_property(name, address, landlord_id) SELECT 'River', 'Park', id FROM party RETURNING id
	)
	INSERT INTO leasing_room(property_id, number, type, status)
	SELECT id, number, kind, status FROM property CROSS JOIN (VALUES
		('101', 'suite', 'rentable'), ('102', 'shared', 'rentable'),
		('103', 'apartment', 'inactive'), ('104', 'house', 'rentable'),
		('P1', 'parking', 'rentable'), ('P2', 'parking', 'inactive')
	) v(number, kind, status)`)
	if err != nil {
		t.Fatal(err)
	}

	// Derive the expected flag from the old rows before either upgrade.
	snapshot := func(row string) string {
		t.Helper()
		var data string
		var count int
		err := db.QueryRowContext(ctx, `SELECT jsonb_agg(`+row+` ORDER BY id)::text, count(*) FROM leasing_room r`).Scan(&data, &count)
		if err != nil || count != 6 {
			t.Fatalf("rooms=%d, err=%v", count, err)
		}
		return data
	}
	before := snapshot("to_jsonb(r)")
	want := snapshot(`to_jsonb(r) || jsonb_build_object('has_meter', r.type <> 'parking')`)
	upgrade := func() {
		t.Helper()
		if _, err := provider.UpByOne(ctx); err != nil {
			t.Fatalf("upgrade to room meters: %v", err)
		}
		if got := snapshot("to_jsonb(r)"); got != want {
			t.Fatalf("after upgrade: got %s, want %s", got, want)
		}
		var required bool
		err := db.QueryRowContext(ctx, `SELECT is_nullable = 'NO' AND data_type = 'boolean'
			FROM information_schema.columns WHERE table_schema = 'public'
			AND table_name = 'leasing_room' AND column_name = 'has_meter'`).Scan(&required)
		if err != nil || !required {
			t.Fatalf("want has_meter boolean NOT NULL, got required=%t, err=%v", required, err)
		}
	}
	upgrade()
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if got := snapshot("to_jsonb(r)"); got != before {
		t.Fatalf("after downgrade: got %s, want %s", got, before)
	}
	upgrade()
}
