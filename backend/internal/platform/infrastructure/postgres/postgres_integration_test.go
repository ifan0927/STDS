//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
)

// openPool connects to DATABASE_URL, which must point at a database with all
// migrations applied (make test does this).
func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL is not set; integration tests need a migrated database")
	}
	pool, err := postgres.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func uniqueID(prefix string) string {
	return prefix + "-" + time.Now().UTC().Format("150405.000000000")
}

func countAudit(t *testing.T, pool *pgxpool.Pool, actorID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM platform_audit_log WHERE actor_id = $1`, actorID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTxRunnerCommitsAndRollsBack(t *testing.T) {
	pool := openPool(t)
	ctx := context.Background()
	tx := postgres.TxRunner{Pool: pool}
	audit := postgres.AuditWriter{Pool: pool}
	entry := func(actor string) usecase.AuditEntry {
		return usecase.AuditEntry{OccurredAt: time.Now().UTC(), ActorID: actor, Action: "platform.test.run"}
	}

	committed := uniqueID("commit")
	if err := tx.InTx(ctx, func(ctx context.Context) error { return audit.Write(ctx, entry(committed)) }); err != nil {
		t.Fatal(err)
	}
	if n := countAudit(t, pool, committed); n != 1 {
		t.Errorf("committed rows = %d, want 1", n)
	}

	rolledBack := uniqueID("rollback")
	boom := errors.New("boom")
	err := tx.InTx(ctx, func(ctx context.Context) error {
		if err := audit.Write(ctx, entry(rolledBack)); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTx() = %v, want boom", err)
	}
	if n := countAudit(t, pool, rolledBack); n != 0 {
		t.Errorf("rolled back rows = %d, want 0", n)
	}
}

func TestTxRunnerRollsBackOnPanic(t *testing.T) {
	pool := openPool(t)
	tx := postgres.TxRunner{Pool: pool}
	actor := uniqueID("panic")

	func() {
		defer func() {
			if recover() == nil {
				t.Error("InTx swallowed the panic")
			}
		}()
		_ = tx.InTx(context.Background(), func(ctx context.Context) error {
			if err := (postgres.AuditWriter{Pool: pool}).Write(ctx, usecase.AuditEntry{
				OccurredAt: time.Now().UTC(), ActorID: actor, Action: "platform.test.run",
			}); err != nil {
				t.Fatal(err)
			}
			panic("boom")
		})
	}()
	if n := countAudit(t, pool, actor); n != 0 {
		t.Errorf("rows after panic = %d, want 0", n)
	}
	if n := pool.Stat().AcquiredConns(); n != 0 {
		t.Errorf("connections still checked out after panic = %d, want 0", n)
	}
}

func TestTxRunnerNestedFailureIsUndone(t *testing.T) {
	pool := openPool(t)
	ctx := context.Background()
	tx := postgres.TxRunner{Pool: pool}
	audit := postgres.AuditWriter{Pool: pool}
	outer, inner := uniqueID("outer"), uniqueID("inner")
	entry := func(actor string) usecase.AuditEntry {
		return usecase.AuditEntry{OccurredAt: time.Now().UTC(), ActorID: actor, Action: "platform.test.run"}
	}

	err := tx.InTx(ctx, func(ctx context.Context) error {
		if err := audit.Write(ctx, entry(outer)); err != nil {
			return err
		}
		// The outer fn swallows the inner failure and commits.
		_ = tx.InTx(ctx, func(ctx context.Context) error {
			if err := audit.Write(ctx, entry(inner)); err != nil {
				return err
			}
			return errors.New("inner failed")
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := countAudit(t, pool, outer); n != 1 {
		t.Errorf("outer rows = %d, want 1", n)
	}
	if n := countAudit(t, pool, inner); n != 0 {
		t.Errorf("rows written by the failed nested InTx = %d, want 0", n)
	}
}

func TestAuditLogIsAppendOnly(t *testing.T) {
	pool := openPool(t)
	ctx := context.Background()
	actor := uniqueID("append")
	if err := (postgres.AuditWriter{Pool: pool}).Write(ctx, usecase.AuditEntry{
		OccurredAt: time.Now().UTC(), ActorID: actor, Action: "platform.test.run",
	}); err != nil {
		t.Fatal(err)
	}

	// Each statement must be stopped by the append-only trigger, not by
	// some other error.
	for name, sql := range map[string]string{
		"update":   `UPDATE platform_audit_log SET action = 'x' WHERE actor_id = $1`,
		"delete":   `DELETE FROM platform_audit_log WHERE actor_id = $1`,
		"truncate": `TRUNCATE platform_audit_log`,
	} {
		var args []any
		if name != "truncate" {
			args = []any{actor}
		}
		_, err := pool.Exec(ctx, sql, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23001" || pgErr.Message != "platform_audit_log is append-only" {
			t.Errorf("%s = %v, want the append-only trigger's restrict_violation", name, err)
		}
	}
	if n := countAudit(t, pool, actor); n != 1 {
		t.Errorf("rows after rejected changes = %d, want 1", n)
	}
}

// idempotencyRecord is a well-formed record for store tests.
func idempotencyRecord(hash string) usecase.IdempotencyRecord {
	return usecase.IdempotencyRecord{Action: "platform.test.run", RequestHash: hash, Result: []byte(`{"ok":true}`)}
}

// A saved key is visible to others only once its transaction commits, and a
// rolled-back transaction leaves no key.
func TestIdempotencyStoreSavesWithTheTransaction(t *testing.T) {
	pool := openPool(t)
	ctx := context.Background()
	tx, store := postgres.TxRunner{Pool: pool}, postgres.IdempotencyStore{}
	actor, now := uniqueID("idem"), time.Now().UTC()
	find := func(key string) (rec usecase.IdempotencyRecord, ok bool) {
		t.Helper()
		err := tx.InTx(ctx, func(ctx context.Context) (err error) {
			rec, ok, err = store.Find(ctx, actor, key)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return rec, ok
	}

	boom := errors.New("boom")
	err := tx.InTx(ctx, func(ctx context.Context) error {
		if err := store.Save(ctx, actor, "rolled-back", idempotencyRecord("h1"), now); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTx() = %v, want boom", err)
	}
	if _, ok := find("rolled-back"); ok {
		t.Error("key saved in a rolled-back transaction still exists")
	}

	err = tx.InTx(ctx, func(ctx context.Context) error {
		if err := store.Save(ctx, actor, "k1", idempotencyRecord("h1"), now); err != nil {
			return err
		}
		if rec, ok, err := store.Find(ctx, actor, "k1"); err != nil || !ok || rec.RequestHash != "h1" {
			t.Errorf("Find() inside the saving transaction = %+v, %v, %v; want the record", rec, ok, err)
		}
		if _, ok := find("k1"); ok {
			t.Error("key visible to another transaction before commit")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := find("k1")
	if !ok || rec.Action != "platform.test.run" || rec.RequestHash != "h1" {
		t.Fatalf("Find() after commit = %+v, %v; want the saved record", rec, ok)
	}
	var result struct{ OK bool }
	if err := json.Unmarshal(rec.Result, &result); err != nil || !result.OK {
		t.Errorf("saved result = %s (%v), want JSON equal to {\"ok\":true}", rec.Result, err)
	}
	if _, ok := find("other-key"); ok {
		t.Error("Find() returned a record for a key that was never saved")
	}

	// The primary key refuses a second record for the same actor and key.
	err = tx.InTx(ctx, func(ctx context.Context) error {
		return store.Save(ctx, actor, "k1", idempotencyRecord("h2"), now)
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Errorf("second Save() = %v, want a unique violation", err)
	}
}

// tryLockSoon retries TryLock for a moment: PostgreSQL releases a dead
// connection's locks as that backend exits, just after the client notices.
func tryLockSoon(t *testing.T, tx postgres.TxRunner, actor, key string) bool {
	t.Helper()
	store := postgres.IdempotencyStore{}
	for range 50 {
		var locked bool
		err := tx.InTx(context.Background(), func(ctx context.Context) (err error) {
			locked, err = store.TryLock(ctx, actor, key)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if locked {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// The lock on a key excludes other transactions without making them wait,
// and ends with its transaction: on commit, on rollback, and when the
// connection dies mid-transaction.
func TestIdempotencyLockLastsExactlyAsLongAsItsTransaction(t *testing.T) {
	pool := openPool(t)
	ctx := context.Background()
	tx, store := postgres.TxRunner{Pool: pool}, postgres.IdempotencyStore{}
	actor := uniqueID("lock")
	tryLock := func(ctx context.Context, key string) bool {
		t.Helper()
		locked, err := store.TryLock(ctx, actor, key)
		if err != nil {
			t.Fatal(err)
		}
		return locked
	}
	fromAnotherTx := func(key string) (locked bool) {
		t.Helper()
		if err := tx.InTx(ctx, func(ctx context.Context) error { locked = tryLock(ctx, key); return nil }); err != nil {
			t.Fatal(err)
		}
		return locked
	}

	boom := errors.New("boom")
	for name, outcome := range map[string]error{"commit": nil, "rollback": boom} {
		key := "k-" + name
		err := tx.InTx(ctx, func(ctx context.Context) error {
			if !tryLock(ctx, key) {
				t.Errorf("%s: first TryLock() = false, want true", name)
			}
			if !tryLock(ctx, key) {
				t.Errorf("%s: TryLock() again in the same transaction = false, want true", name)
			}
			if fromAnotherTx(key) {
				t.Errorf("%s: another transaction took a held lock", name)
			}
			if !fromAnotherTx("unrelated-" + key) {
				t.Errorf("%s: a different key looked locked", name)
			}
			return outcome
		})
		if !errors.Is(err, outcome) {
			t.Fatalf("%s: InTx() = %v, want %v", name, err, outcome)
		}
		if !fromAnotherTx(key) {
			t.Errorf("%s: lock still held after the transaction ended", name)
		}
	}

	// The connection dies while the lock is held, as when the process or
	// the network fails mid-request.
	err := tx.InTx(ctx, func(ctx context.Context) error {
		if !tryLock(ctx, "k-crash") {
			t.Error("crash: first TryLock() = false, want true")
		}
		_, err := postgres.Conn(ctx, pool).Exec(ctx, `SELECT pg_terminate_backend(pg_backend_pid())`)
		return err
	})
	if err == nil {
		t.Fatal("transaction on a terminated connection reported success")
	}
	if !tryLockSoon(t, tx, actor, "k-crash") {
		t.Error("crash: lock still held after its connection died")
	}
}
