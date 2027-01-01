//go:build integration

package server_test

import (
	"crypto/rand"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestLEASE_049_VoidFieldsTogetherAndImmutable(t *testing.T) {
	tx, _, in := receiptFixture(t)
	id := addLease(t, tx, in.RoomID)
	reject := func(name string, actor, at, reason any) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			sp, err := tx.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			_, err = sp.Exec(t.Context(), `UPDATE leasing_lease
				SET voided_by=$2, voided_at=$3, void_reason=$4 WHERE id=$1`, id, actor, at, reason)
			if rollbackErr := sp.Rollback(t.Context()); rollbackErr != nil {
				t.Fatal(rollbackErr)
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || (pgErr.Code != "23514" && pgErr.Code != "P0001") {
				t.Errorf("expected a check or trigger rejection, got %v", err)
			}
		})
	}
	const at, reason = "2026-01-01T04:00:00Z", "重複"
	reject("actor only", adminID, nil, nil)
	reject("time only", nil, at, nil)
	reject("reason only", nil, nil, reason)
	reject("missing actor", nil, at, reason)
	reject("missing time", adminID, nil, reason)
	reject("missing reason", adminID, at, nil)

	markLeaseVoided(t, tx, id, adminID, at, reason)
	reject("undo", nil, nil, nil)
	reject("replace actor", activeID, at, reason)
	reject("replace time", adminID, "2026-01-01T04:00:01Z", reason)
	reject("replace reason", adminID, at, "日期錯誤")
}

func TestLEASE_049_VoidedLeaseMigrationRoundTrip(t *testing.T) {
	// Never roll back the database shared by integration tests.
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
	if _, err := provider.UpTo(ctx, 20261230000002); err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `WITH party AS (
		INSERT INTO leasing_party(category, name) VALUES ('person', 'Sample') RETURNING id
	), property AS (
		INSERT INTO leasing_property(name, address, landlord_id) SELECT 'River', 'Park', id FROM party RETURNING id
	), room AS (
		INSERT INTO leasing_room(property_id, number, type) SELECT id, '101', 'suite' FROM property RETURNING id
	), lease AS (
		INSERT INTO leasing_lease(room_id, tenant_id, start_date, end_date, cycle, monthly_rent, billing_half_months, source_system, legacy_id)
		SELECT room.id, party.id, '2026-01-01', '2026-01-31', 'monthly', 5800, 2, 'sample', '1' FROM room, party RETURNING id
	), charge AS (
		INSERT INTO leasing_charge(lease_id, kind, period_start_date, period_end_date, due_date, amount,
			cycle, monthly_rent, billing_half_months, full_period_start_date)
		SELECT id, 'rent', '2026-01-01', '2026-01-31', '2026-01-01', 5800, 'monthly', 5800, 2, '2026-01-01'
		FROM lease RETURNING id
	), handler AS (
		INSERT INTO platform_user(email, created_at, updated_at) VALUES ('handler@example.test', now(), now()) RETURNING id
	)
	INSERT INTO leasing_receipt(charge_id, amount, received_date, method, handled_by, recorded_at)
	SELECT charge.id, 3000, '2026-01-01', 'cash', handler.id, now() FROM charge, handler`)
	if err != nil {
		t.Fatal(err)
	}

	snapshot := func(leaseRow string) string {
		t.Helper()
		var data string
		err := db.QueryRowContext(ctx, `SELECT jsonb_build_array(
			(SELECT jsonb_agg(`+leaseRow+` ORDER BY id) FROM leasing_lease l),
			(SELECT jsonb_agg(c ORDER BY id) FROM leasing_charge c),
			(SELECT jsonb_agg(r ORDER BY id) FROM leasing_receipt r),
			(SELECT jsonb_agg(b ORDER BY charge_id) FROM leasing_charge_balance b)
		)::text WHERE (SELECT count(*) FROM leasing_receipt)=1`).Scan(&data)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	before := snapshot("to_jsonb(l)")
	want := snapshot(`to_jsonb(l) || jsonb_build_object('voided_by', NULL, 'voided_at', NULL, 'void_reason', NULL)`)
	upgrade := func() {
		t.Helper()
		if _, err := provider.UpTo(ctx, 20270101000001); err != nil {
			t.Fatal(err)
		}
		if got := snapshot("to_jsonb(l)"); got != want {
			t.Fatalf("after upgrade: got %s, want %s", got, want)
		}
	}
	upgrade()
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if got := snapshot("to_jsonb(l)"); got != before {
		t.Fatalf("after downgrade: got %s, want %s", got, before)
	}
	upgrade()
}
