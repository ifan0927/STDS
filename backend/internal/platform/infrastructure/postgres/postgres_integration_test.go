//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application"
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

func TestIdempotencyStore(t *testing.T) {
	pool := openPool(t)
	ctx := context.Background()
	store := postgres.IdempotencyStore{Pool: pool}
	actor, key, now := uniqueID("idem"), "k1", time.Now().UTC()

	if _, claimed, err := store.Claim(ctx, actor, key, "h1", now); err != nil || !claimed {
		t.Fatalf("first Claim() claimed=%v err=%v, want claimed", claimed, err)
	}
	rec, claimed, err := store.Claim(ctx, actor, key, "h1", now)
	if err != nil || claimed || rec.RequestHash != "h1" || rec.Response != nil {
		t.Fatalf("second Claim() = %+v, %v, %v; want in-progress record", rec, claimed, err)
	}

	resp := application.StoredResponse{Status: 201, ContentType: "application/json", Body: []byte(`{"ok":true}`)}
	if err := store.Complete(ctx, actor, key, resp); err != nil {
		t.Fatal(err)
	}
	rec, _, err = store.Claim(ctx, actor, key, "h1", now)
	if err != nil || rec.Response == nil || rec.Response.Status != 201 || string(rec.Response.Body) != `{"ok":true}` {
		t.Fatalf("Claim() after Complete = %+v, %v; want stored response", rec, err)
	}

	other := "k2"
	if _, _, err := store.Claim(ctx, actor, other, "h2", now); err != nil {
		t.Fatal(err)
	}
	if err := store.Release(ctx, actor, other); err != nil {
		t.Fatal(err)
	}
	if _, claimed, err := store.Claim(ctx, actor, other, "h2", now); err != nil || !claimed {
		t.Errorf("Claim() after Release claimed=%v err=%v, want claimed", claimed, err)
	}
}
