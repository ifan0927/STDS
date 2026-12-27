package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres/queries"
)

// IdempotencyStore implements usecase.IdempotencyStore on
// platform_idempotency_key. It has no pool: every method runs on the
// transaction in ctx and fails when there is none, because a key is only
// meaningful as part of the use case's own transaction.
type IdempotencyStore struct{}

func idempotencyTx(ctx context.Context) (*queries.Queries, error) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	if !ok {
		return nil, errors.New("postgres: idempotency key used outside a transaction")
	}
	return queries.New(tx), nil
}

// TryLock implements usecase.IdempotencyStore with a transaction-level
// advisory lock on a hash of the actor and key. PostgreSQL releases it when
// the transaction commits, rolls back, or loses its connection, so a
// request that dies cannot leave a key locked. Two different keys with the
// same hash would only make one of them look busy for a moment.
func (IdempotencyStore) TryLock(ctx context.Context, actorID, key string) (bool, error) {
	q, err := idempotencyTx(ctx)
	if err != nil {
		return false, err
	}
	locked, err := q.TryLockIdempotencyKey(ctx, queries.TryLockIdempotencyKeyParams{ActorID: actorID, Key: key})
	if err != nil {
		return false, fmt.Errorf("postgres: lock idempotency key: %w", err)
	}
	return locked, nil
}

// Find implements usecase.IdempotencyStore.
func (IdempotencyStore) Find(ctx context.Context, actorID, key string) (usecase.IdempotencyRecord, bool, error) {
	q, err := idempotencyTx(ctx)
	if err != nil {
		return usecase.IdempotencyRecord{}, false, err
	}
	row, err := q.FindIdempotencyKey(ctx, queries.FindIdempotencyKeyParams{ActorID: actorID, Key: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return usecase.IdempotencyRecord{}, false, nil
	}
	if err != nil {
		return usecase.IdempotencyRecord{}, false, fmt.Errorf("postgres: read idempotency key: %w", err)
	}
	rec := usecase.IdempotencyRecord{Action: usecase.Action(row.Action), Refused: row.Refused, Result: row.Result}
	if row.RequestHash != nil {
		rec.RequestHash = *row.RequestHash
	}
	return rec, true, nil
}

// Save implements usecase.IdempotencyStore. The primary key rejects a
// second row for the same actor and key.
func (IdempotencyStore) Save(ctx context.Context, actorID, key string, rec usecase.IdempotencyRecord, now time.Time) error {
	q, err := idempotencyTx(ctx)
	if err != nil {
		return err
	}
	var hash *string
	if !rec.Refused {
		hash = &rec.RequestHash
	}
	err = q.SaveIdempotencyKey(ctx, queries.SaveIdempotencyKeyParams{
		ActorID: actorID, Key: key, Action: string(rec.Action), RequestHash: hash, Refused: rec.Refused,
		Result: rec.Result, CreatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("postgres: save idempotency key: %w", err)
	}
	return nil
}

// DeleteBefore implements application.IdempotencyPurger. A resend of a key
// being deleted either still finds its result or runs again; it never
// waits for the deletion.
func (IdempotencyStore) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	q, err := idempotencyTx(ctx)
	if err != nil {
		return 0, err
	}
	n, err := q.DeleteIdempotencyKeysBefore(ctx, cutoff)
	if err != nil {
		return 0, fmt.Errorf("postgres: delete idempotency keys: %w", err)
	}
	return n, nil
}
