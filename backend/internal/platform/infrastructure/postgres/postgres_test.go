package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/platform/infrastructure/postgres"
)

// fakeTx records transaction control statements. Only Begin, Commit, and
// Rollback are implemented; any other call panics through the nil pgx.Tx.
type fakeTx struct {
	pgx.Tx
	name   string
	log    *[]string
	closed bool
}

func (t *fakeTx) Begin(context.Context) (pgx.Tx, error) {
	*t.log = append(*t.log, "savepoint")
	return &fakeTx{name: "savepoint", log: t.log}, nil
}

func (t *fakeTx) Commit(context.Context) error {
	if t.closed {
		return pgx.ErrTxClosed
	}
	t.closed = true
	*t.log = append(*t.log, "commit "+t.name)
	return nil
}

func (t *fakeTx) Rollback(context.Context) error {
	if t.closed {
		return pgx.ErrTxClosed
	}
	t.closed = true
	*t.log = append(*t.log, "rollback "+t.name)
	return nil
}

type fakePool struct{ log []string }

func (p *fakePool) Begin(context.Context) (pgx.Tx, error) {
	p.log = append(p.log, "begin")
	return &fakeTx{name: "tx", log: &p.log}, nil
}

func TestInTxCommitsOrRollsBack(t *testing.T) {
	pool := &fakePool{}
	r := postgres.TxRunner{Pool: pool}
	if err := r.InTx(context.Background(), func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := r.InTx(context.Background(), func(context.Context) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("InTx() = %v, want boom", err)
	}
	want := []string{"begin", "commit tx", "begin", "rollback tx"}
	if !slices.Equal(pool.log, want) {
		t.Errorf("statements = %v, want %v", pool.log, want)
	}
}

// A panic in fn must not leave the transaction open (and its connection
// checked out of the pool).
func TestInTxRollsBackOnPanic(t *testing.T) {
	pool := &fakePool{}
	r := postgres.TxRunner{Pool: pool}

	got := catchPanic(func() {
		_ = r.InTx(context.Background(), func(context.Context) error { panic("fn panicked") })
	})
	if got != "fn panicked" {
		t.Fatalf("recovered %v, want the original panic re-raised", got)
	}
	if want := []string{"begin", "rollback tx"}; !slices.Equal(pool.log, want) {
		t.Errorf("statements = %v, want %v", pool.log, want)
	}
}

// A failed nested InTx must undo its own writes even when the outer fn
// swallows the error and commits.
func TestNestedInTxUsesSavepoint(t *testing.T) {
	pool := &fakePool{}
	r := postgres.TxRunner{Pool: pool}
	var outerTx, innerTx postgres.DBTX

	err := r.InTx(context.Background(), func(ctx context.Context) error {
		outerTx = postgres.Conn(ctx, nil)
		_ = r.InTx(ctx, func(ctx context.Context) error {
			innerTx = postgres.Conn(ctx, nil)
			return errors.New("inner failed")
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"begin", "savepoint", "rollback savepoint", "commit tx"}
	if !slices.Equal(pool.log, want) {
		t.Errorf("statements = %v, want %v", pool.log, want)
	}
	if innerTx == nil || innerTx == outerTx {
		t.Error("inner fn did not run on its own savepoint")
	}
}

func TestNestedInTxPanicRollsBackBoth(t *testing.T) {
	pool := &fakePool{}
	r := postgres.TxRunner{Pool: pool}

	catchPanic(func() {
		_ = r.InTx(context.Background(), func(ctx context.Context) error {
			return r.InTx(ctx, func(context.Context) error { panic("inner panicked") })
		})
	})
	want := []string{"begin", "savepoint", "rollback savepoint", "rollback tx"}
	if !slices.Equal(pool.log, want) {
		t.Errorf("statements = %v, want %v", pool.log, want)
	}
}

func catchPanic(fn func()) (recovered any) {
	defer func() { recovered = recover() }()
	fn()
	return nil
}
