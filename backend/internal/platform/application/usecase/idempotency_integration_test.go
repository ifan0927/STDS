//go:build integration

package usecase_test

// These tests prove the idempotency guarantees end to end on PostgreSQL,
// with the real transaction runner, audit writer, and idempotency store.
// They live in this package because only its tests can declare a test-only
// action (export_test.go); they are the one place where application-layer
// test code is wired to infrastructure.

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres"
)

// pgProof is the minimal write use case on PostgreSQL. Each run inserts one
// row through the transaction in its context (an audit-log row with action
// platform.test.body stands in for business data), and the framework adds
// the use case's own audit entry. Counting both for one target tells how
// often the use case really ran and committed.
type pgProof struct {
	t     *testing.T
	uc    usecase.UseCase[string, receipt]
	actor usecase.Actor
	runs  atomic.Int32
	// hook, when set, runs inside the body after its write.
	hook  func(ctx context.Context) error
	count func(sql string, args ...any) int
	// terminate is a hook that kills the transaction's own connection.
	terminate func(ctx context.Context) error
}

func newPgProof(t *testing.T) *pgProof {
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

	p := &pgProof{t: t, actor: usecase.Actor{
		UserID: "proof-" + time.Now().UTC().Format("150405.000000000"), Roles: []usecase.Role{usecase.RoleAdmin},
	}}
	p.count = func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	deps := usecase.NewDeps(postgres.TxRunner{Pool: pool}, postgres.AuditWriter{Pool: pool}, postgres.IdempotencyStore{}, time.Now)
	p.uc = usecase.New(deps, usecase.ActionTestWrite,
		usecase.AuditTarget(func(in string, _ receipt) (string, string) { return "row", in }),
		func(ctx context.Context, c usecase.Call, in string) (receipt, error) {
			run := int(p.runs.Add(1))
			_, err := postgres.Conn(ctx, pool).Exec(ctx, `
				INSERT INTO platform_audit_log (occurred_at, actor_id, action, target_type, target_id)
				VALUES ($1, $2, 'platform.test.body', 'row', $3)`, c.Now, c.Actor.UserID, in)
			if err != nil {
				return receipt{}, err
			}
			if p.hook != nil {
				if err := p.hook(ctx); err != nil {
					return receipt{}, err
				}
			}
			return receipt{Row: in, Run: run}, nil
		})
	p.terminate = func(ctx context.Context) error {
		_, err := postgres.Conn(ctx, pool).Exec(ctx, `SELECT pg_terminate_backend(pg_backend_pid())`)
		return err
	}
	return p
}

// committed returns how many body rows, audit entries, and idempotency
// keys the actor has in the database.
func (p *pgProof) committed() (bodyRows, auditEntries, keys int) {
	p.t.Helper()
	const byAction = `SELECT count(*) FROM platform_audit_log WHERE actor_id = $1 AND action = $2`
	return p.count(byAction, p.actor.UserID, "platform.test.body"),
		p.count(byAction, p.actor.UserID, string(usecase.ActionTestWrite)),
		p.count(`SELECT count(*) FROM platform_idempotency_key WHERE actor_id = $1`, p.actor.UserID)
}

func (p *pgProof) assertCommitted(when string, wantBody, wantAudit, wantKeys int) {
	p.t.Helper()
	body, audit, keys := p.committed()
	if body != wantBody || audit != wantAudit || keys != wantKeys {
		p.t.Errorf("%s: body rows = %d, audit entries = %d, keys = %d; want %d, %d, %d",
			when, body, audit, keys, wantBody, wantAudit, wantKeys)
	}
}

func TestPostgresIdempotentResendDoesNotRunAgain(t *testing.T) {
	p := newPgProof(t)
	ctx := context.Background()

	first, err := p.uc.ExecuteIdempotent(ctx, p.actor, "k1", "r1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.uc.ExecuteIdempotent(ctx, p.actor, "k1", "r1")
	if err != nil {
		t.Fatal(err)
	}

	if second != first || first != (receipt{Row: "r1", Run: 1}) {
		t.Errorf("first = %+v, resend = %+v; want both the first run's result", first, second)
	}
	if n := p.runs.Load(); n != 1 {
		t.Errorf("body runs = %d, want 1", n)
	}
	p.assertCommitted("after a resend", 1, 1, 1)

	if _, err := p.uc.ExecuteIdempotent(ctx, p.actor, "k1", "r2"); !isCode(err, domain.ErrIdempotencyKeyReused) {
		t.Errorf("same key, different input = %v, want %s", err, domain.ErrIdempotencyKeyReused.ID())
	}
	p.assertCommitted("after a reused key", 1, 1, 1)
}

func TestPostgresIdempotentResendChecksCurrentPermission(t *testing.T) {
	p := newPgProof(t)
	ctx := context.Background()
	if _, err := p.uc.ExecuteIdempotent(ctx, p.actor, "k1", "r1"); err != nil {
		t.Fatal(err)
	}

	demoted := usecase.Actor{UserID: p.actor.UserID}
	out, err := p.uc.ExecuteIdempotent(ctx, demoted, "k1", "r1")

	if !isCode(err, domain.ErrForbidden) || out != (receipt{}) {
		t.Errorf("resend without the role = %+v, %v; want nothing and forbidden", out, err)
	}
	p.assertCommitted("after the refused resend", 1, 1, 1)
}

func TestPostgresIdempotentConcurrentResendDoesNotRunAgain(t *testing.T) {
	p := newPgProof(t)
	ctx := context.Background()
	started, release := make(chan struct{}), make(chan struct{})
	p.hook = func(context.Context) error {
		close(started)
		<-release
		return nil
	}

	type result struct {
		out receipt
		err error
	}
	firstDone := make(chan result, 1)
	go func() {
		out, err := p.uc.ExecuteIdempotent(ctx, p.actor, "k1", "r1")
		firstDone <- result{out, err}
	}()
	select {
	case <-started: // the first request holds the key and has written its row
	case r := <-firstDone:
		t.Fatalf("first request ended before its body ran: %+v, %v", r.out, r.err)
	}
	p.hook = nil

	if _, err := p.uc.ExecuteIdempotent(ctx, p.actor, "k1", "r1"); !isCode(err, domain.ErrIdempotencyInProgress) {
		t.Errorf("resend during the first request = %v, want %s", err, domain.ErrIdempotencyInProgress.ID())
	}
	p.assertCommitted("while the first request runs", 0, 0, 0)

	close(release)
	first := <-firstDone
	if first.err != nil {
		t.Fatal(first.err)
	}
	later, err := p.uc.ExecuteIdempotent(ctx, p.actor, "k1", "r1")
	if err != nil || later != first.out {
		t.Errorf("resend after the first request = %+v, %v; want its result %+v", later, err, first.out)
	}
	if n := p.runs.Load(); n != 1 {
		t.Errorf("body runs = %d, want 1", n)
	}
	p.assertCommitted("after both requests", 1, 1, 1)
}

// retrySoon sends the key again until it is no longer reported as in
// progress: PostgreSQL releases a dead connection's lock as that backend
// exits, just after the client notices.
func (p *pgProof) retrySoon(key, in string) (receipt, error) {
	var (
		out receipt
		err error
	)
	for range 50 {
		out, err = p.uc.ExecuteIdempotent(context.Background(), p.actor, key, in)
		if !isCode(err, domain.ErrIdempotencyInProgress) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return out, err
}

// Whatever stops the first attempt after it wrote its row, nothing stays
// committed and the key is neither saved nor locked: sending it again runs
// the use case once.
func TestPostgresIdempotentCallCanBeRetriedAfterFailure(t *testing.T) {
	boom := errors.New("boom")
	failures := map[string]func(p *pgProof) func(context.Context) error{
		"body fails": func(*pgProof) func(context.Context) error { return func(context.Context) error { return boom } },
		"body panics": func(*pgProof) func(context.Context) error {
			return func(context.Context) error { panic("body panicked") }
		},
		// The connection is cut mid-transaction, as when the process or
		// the network fails before the commit.
		"connection dies": func(p *pgProof) func(context.Context) error { return p.terminate },
	}
	for name, failure := range failures {
		t.Run(name, func(t *testing.T) {
			p := newPgProof(t)
			p.hook = failure(p)

			func() {
				defer func() { _ = recover() }()
				if _, err := p.uc.ExecuteIdempotent(context.Background(), p.actor, "k1", "r1"); err == nil {
					t.Error("failed attempt reported success")
				}
			}()
			p.assertCommitted("after the failed attempt", 0, 0, 0)

			p.hook = nil
			out, err := p.retrySoon("k1", "r1")
			if err != nil || out.Row != "r1" {
				t.Fatalf("retry = %+v, %v; want success", out, err)
			}
			p.assertCommitted("after the retry", 1, 1, 1)

			again, err := p.uc.ExecuteIdempotent(context.Background(), p.actor, "k1", "r1")
			if err != nil || again != out {
				t.Errorf("resend after the retry = %+v, %v; want %+v", again, err, out)
			}
			p.assertCommitted("after the resend", 1, 1, 1)
		})
	}
}
