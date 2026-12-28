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
