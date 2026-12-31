//go:build integration

package server_test

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The existing May receipt must not prevent an adjustment to June.
func unpaidJuneCharge(t *testing.T) (*pgxpool.Pool, string, string) {
	t.Helper()
	shared := openDB(t)
	_, in := concurrentLeaseFixture(t, shared)
	pool := receiptPool(t, shared)
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	lease, _ := rentReceipt(t, tx, in)
	charge := insertLeaseRow(t, tx, insertCharge, lease, "rent", "2026-06-01", "2026-06-30", 8000)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return pool, lease, charge
}

func TestLEASE_042_ConcurrentReceiptBeforeAdjustment(t *testing.T) {
	pool, lease, charge := unpaidJuneCharge(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	s := facilityServer(t, pool, conn)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var requests sync.WaitGroup
	defer requests.Wait()
	defer func() { _ = tx.Rollback(t.Context()) }()
	var locked string
	if err := tx.QueryRow(ctx, "SELECT id FROM leasing_lease WHERE id=$1 FOR UPDATE", lease).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	insertLeaseRow(t, tx, insertReceipt, charge, 1000, "cash", activeID)

	result := make(chan *httptest.ResponseRecorder, 1)
	pid := conn.Conn().PgConn().PID()
	requests.Go(func() {
		_, rec := s.send(adjustCharge(asAdmin, lease, charge, 5500))
		result <- rec
	})
	for {
		var blocked bool
		if err := tx.QueryRow(ctx, "SELECT pg_backend_pid() = ANY(pg_blocking_pids($1))", pid).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case early := <-result:
			t.Fatalf("adjustment finished before receipt commit: %d %s", early.Code, early.Body)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wantVoidProblem(t, <-result, 409, chargeHasReceipts)
	if n := countRows(t, pool, "SELECT count(*) FROM leasing_charge_adjustment WHERE charge_id=$1", charge); n != 0 {
		t.Errorf("stored %d adjustments after receipt", n)
	}
}

func TestLEASE_042_AdjustChargeLockOrder(t *testing.T) {
	pool, lease, charge := unpaidJuneCharge(t)
	trace := &leaseTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	s := facilityServer(t, pool, conn)
	_, rec := s.send(adjustCharge(asStaff, lease, charge, 5500))
	if rec.Code != 200 {
		t.Fatalf("adjust = %d %s", rec.Code, rec.Body)
	}
	lock := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "from leasing_lease ") && strings.Contains(sql, "for update")
	})
	read := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "from leasing_charge") || strings.Contains(sql, "join leasing_charge") || strings.Contains(sql, "leasing_receipt")
	})
	if lock < 0 || read <= lock {
		t.Errorf("want lease lock before reading charge: %q", trace.statements)
	}
}
