package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

// purger records the cutoff it is called with, inside db's transaction.
type purger struct {
	db     *memStore
	cutoff time.Time
	err    error
}

func (p *purger) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	_, err := p.db.tx(ctx, "purge idempotency keys")
	defer p.db.mu.Unlock()
	p.cutoff = cutoff
	return 3, errors.Join(err, p.err)
}

func TestPurgeIdempotencyKeys(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	db := newMemStore()
	keys := &purger{db: db}
	jobs := application.NewJobs(usecase.NewDeps(db, db, nil, func() time.Time { return now }), keys)

	n, err := jobs.PurgeIdempotencyKeys.Execute(context.Background(), struct{}{})
	if err != nil || n != 3 {
		t.Errorf("Execute() = %d, %v; want the 3 deleted results", n, err)
	}
	if want := now.Add(-24 * time.Hour); !keys.cutoff.Equal(want) {
		t.Errorf("cutoff = %v, want 24 hours before the framework's clock, %v", keys.cutoff, want)
	}
	if len(db.misuse) != 0 || len(db.state.audit) != 0 {
		t.Errorf("misuse = %v, audit = %v; want one transaction and no audit entry", db.misuse, db.state.audit)
	}

	keys.err = errors.New("boom")
	if _, err := jobs.PurgeIdempotencyKeys.Execute(context.Background(), struct{}{}); !errors.Is(err, keys.err) {
		t.Errorf("Execute() = %v, want the store's error", err)
	}
}
