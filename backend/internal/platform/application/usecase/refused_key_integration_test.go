//go:build integration

package usecase_test

import (
	"context"
	"testing"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

func TestPostgresLateOriginalAfterRefusedRetry(t *testing.T) {
	p := newPgProof(t)
	ctx := t.Context()
	// The original is still in transit. Only the retry reaches the
	// operation while the business constraint applies.
	send := func() error {
		_, err := p.uc.ExecuteIdempotent(ctx, p.actor, "key", "row")
		return err
	}
	arrive := make(chan struct{})
	original := make(chan error, 1)
	go func() {
		<-arrive
		original <- send()
	}()

	p.hook = func(context.Context) error { return domain.New(domain.ErrInvalidRequest) }
	retry := send()
	p.hook = nil
	close(arrive)
	late := <-original
	if !isCode(retry, domain.ErrInvalidRequest) || !usecase.OperationRefused(retry) {
		t.Fatalf("retry = %v, want marked business refusal", retry)
	}
	if !isCode(late, domain.ErrIdempotencyKeyRefused) || !usecase.OperationRefused(late) || p.runs.Load() != 1 {
		t.Fatalf("original = %v, runs = %d, want refused key without execution", late, p.runs.Load())
	}
	p.assertCommitted("after late arrival", 0, 0, 1)
	if n := p.count(`SELECT count(*) FROM platform_idempotency_key
        WHERE actor_id = $1 AND key = 'key' AND refused AND result IS NULL AND request_hash IS NULL`, p.actor.UserID); n != 1 {
		t.Fatalf("got %d bare refusal markers, want one", n)
	}
}
