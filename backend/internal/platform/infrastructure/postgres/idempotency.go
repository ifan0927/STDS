package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/platform/application/usecase"
)

// IdempotencyStore implements usecase.IdempotencyStore on
// platform_idempotency_key. It has no pool: every method runs on the
// transaction in ctx and fails when there is none, because a key is only
// meaningful as part of the use case's own transaction.
type IdempotencyStore struct{}

func idempotencyTx(ctx context.Context) (pgx.Tx, error) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	if !ok {
		return nil, errors.New("postgres: idempotency key used outside a transaction")
	}
	return tx, nil
}

// TryLock implements usecase.IdempotencyStore with a transaction-level
// advisory lock on a hash of the actor and key. PostgreSQL releases it when
// the transaction commits, rolls back, or loses its connection, so a
// request that dies cannot leave a key locked. Two different keys with the
// same hash would only make one of them look busy for a moment.
func (IdempotencyStore) TryLock(ctx context.Context, actorID, key string) (bool, error) {
	tx, err := idempotencyTx(ctx)
	if err != nil {
		return false, err
	}
	var locked bool
	err = tx.QueryRow(ctx, `
		SELECT pg_try_advisory_xact_lock(
			hashtextextended('platform_idempotency_key/' || $1::text || '/' || $2::text, 0))`,
		actorID, key).Scan(&locked)
	if err != nil {
		return false, fmt.Errorf("postgres: lock idempotency key: %w", err)
	}
	return locked, nil
}

// Find implements usecase.IdempotencyStore.
func (IdempotencyStore) Find(ctx context.Context, actorID, key string) (usecase.IdempotencyRecord, bool, error) {
	tx, err := idempotencyTx(ctx)
	if err != nil {
		return usecase.IdempotencyRecord{}, false, err
	}
	var (
		rec    usecase.IdempotencyRecord
		action string
	)
	err = tx.QueryRow(ctx, `
		SELECT action, request_hash, result
		FROM platform_idempotency_key
		WHERE actor_id = $1 AND key = $2`,
		actorID, key).Scan(&action, &rec.RequestHash, &rec.Result)
	if errors.Is(err, pgx.ErrNoRows) {
		return usecase.IdempotencyRecord{}, false, nil
	}
	if err != nil {
		return usecase.IdempotencyRecord{}, false, fmt.Errorf("postgres: read idempotency key: %w", err)
	}
	rec.Action = usecase.Action(action)
	return rec, true, nil
}

// Save implements usecase.IdempotencyStore. The primary key rejects a
// second row for the same actor and key.
func (IdempotencyStore) Save(ctx context.Context, actorID, key string, rec usecase.IdempotencyRecord, now time.Time) error {
	tx, err := idempotencyTx(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO platform_idempotency_key (actor_id, key, action, request_hash, result, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		actorID, key, string(rec.Action), rec.RequestHash, rec.Result, now)
	if err != nil {
		return fmt.Errorf("postgres: save idempotency key: %w", err)
	}
	return nil
}
