//go:build integration

package server_test

import (
	"context"
	"crypto/rand"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Both connections must see committed receipts. Keep the append-only tables
// and their triggers in a disposable schema in the shared test database.
// Rooms, parties, audits and idempotency keys still use the public schema.
func receiptPool(t *testing.T, shared *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	schema := pgx.Identifier{"receipts_" + rand.Text()}.Sanitize()
	if _, err := shared.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := shared.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg := shared.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, "CREATE TABLE platform_user (LIKE public.platform_user INCLUDING ALL)"); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{
		"20261228000001_leasing_lease.sql",
		"20261230000001_leasing_charge_balance.sql",
		"20261230000002_leasing_lease_change.sql",
		"20270101000001_leasing_lease_void.sql",
	} {
		sql, err := os.ReadFile("../../migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		up, _, ok := strings.Cut(string(sql), "-- +goose Down")
		if !ok {
			t.Fatalf("missing migration boundary in %s", file)
		}
		if _, err := pool.Exec(ctx, up); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

func rentReceipt(t *testing.T, tx pgx.Tx, in leaseTerms) (string, string) {
	t.Helper()
	for _, user := range contractPeople() {
		if !user.LoggedIn || !user.Active {
			continue
		}
		if _, err := tx.Exec(t.Context(), `INSERT INTO platform_user(id, email, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4)`, user.ID, user.Email, user.DisplayName, user.CreatedAt); err != nil {
			t.Fatal(err)
		}
	}
	lease := insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-05-01", "2027-04-30", "monthly", 8000, 2)
	receipt := insertLeaseRow(t, tx, insertReceipt, addRentCharge(t, tx, lease), 3000, "cash", activeID)
	return lease, receipt
}

func TestLEASE_041_ConcurrentReceiptVoids(t *testing.T) {
	shared := openDB(t)
	_, in := concurrentLeaseFixture(t, shared)
	pool := receiptPool(t, shared)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	lease, receipt := rentReceipt(t, tx, in)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	first := voidReceipt(asAdmin, lease, receipt, "重複")
	second := voidReceipt(asStaff, lease, receipt, "金額錯誤")
	second.idempotencyKey = "second-" + receipt
	loser := runBlockedPropertyRequest(t, ctx, pool, first, second, 200, "")
	wantVoidProblem(t, loser, 409, alreadyVoided)
	voids := countRows(t, pool, "SELECT count(*) FROM leasing_receipt_void WHERE receipt_id=$1", receipt)
	audits := countRows(t, shared, "SELECT count(*) FROM platform_audit_log WHERE action='leasing.receipt.void' AND target_id=$1", receipt)
	if voids != 1 || audits != 1 {
		t.Errorf("voids = %d, audits = %d, want one each", voids, audits)
	}
}

func TestLEASE_041_VoidReceiptLockOrder(t *testing.T) {
	pool := openDB(t)
	_, in := concurrentLeaseFixture(t, pool)
	trace := &leaseTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	tx, err := conn.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	lease, receipt := rentReceipt(t, tx, in)
	s := facilityServer(t, pool, tx)
	trace.statements = nil
	_, rec := s.send(voidReceipt(asAdmin, lease, receipt, "誤記"))
	if rec.Code != 200 {
		t.Fatalf("void = %d %s", rec.Code, rec.Body)
	}
	lock := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "from leasing_lease ") && strings.Contains(sql, "for update")
	})
	read := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "leasing_receipt") || strings.Contains(sql, "leasing_charge_balance")
	})
	if lock < 0 || read <= lock {
		t.Errorf("want lease lock before reading receipts: %q", trace.statements)
	}
}
