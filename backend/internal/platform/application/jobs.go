package application

import (
	"context"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// IdempotencyPurger deletes saved results of requests sent with an
// idempotency key.
type IdempotencyPurger interface {
	// DeleteBefore deletes the results saved before cutoff, for every
	// actor, and returns how many there were.
	DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

// Jobs exposes the background jobs (docs/adr/0026). Nobody asks for them,
// so they are exempt operations. Every job may run again at any time: a
// missed run is made up for by the next one.
type Jobs struct {
	// PurgeIdempotencyKeys deletes the results past their retention and
	// returns how many it deleted.
	PurgeIdempotencyKeys usecase.Exempt[struct{}, int64]
}

// NewJobs builds the background jobs.
func NewJobs(deps *usecase.Deps, keys IdempotencyPurger) *Jobs {
	return &Jobs{
		PurgeIdempotencyKeys: usecase.NewExempt(deps, usecase.ActionIdempotencyKeyPurge,
			usecase.NoAudit[struct{}, int64](), usecase.NoPrepare[struct{}],
			func(ctx context.Context, c usecase.Call, _ struct{}) (int64, error) {
				return keys.DeleteBefore(ctx, domain.IdempotencyCutoff(c.Now))
			}),
	}
}
