package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application"
)

// IdempotencyStore implements application.IdempotencyStore on platform_idempotency_key.
// It runs outside use case transactions: the claim must be visible to a
// concurrent resend before the first request finishes.
type IdempotencyStore struct {
	Pool *pgxpool.Pool
}

// Claim inserts key as in progress, or returns the existing record.
func (s IdempotencyStore) Claim(ctx context.Context, actorID, key, hash string, now time.Time) (application.IdempotencyRecord, bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO platform_idempotency_key (actor_id, key, request_hash, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (actor_id, key) DO NOTHING`,
		actorID, key, hash, now)
	if err != nil {
		return application.IdempotencyRecord{}, false, fmt.Errorf("postgres: claim idempotency key: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return application.IdempotencyRecord{}, true, nil
	}

	var (
		rec         application.IdempotencyRecord
		status      *int
		contentType *string
		body        []byte
	)
	err = s.Pool.QueryRow(ctx, `
		SELECT request_hash, response_status, response_content_type, response_body
		FROM platform_idempotency_key
		WHERE actor_id = $1 AND key = $2`,
		actorID, key).Scan(&rec.RequestHash, &status, &contentType, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		// Released between our insert attempt and this read; the client may retry.
		return application.IdempotencyRecord{RequestHash: hash}, false, nil
	}
	if err != nil {
		return application.IdempotencyRecord{}, false, fmt.Errorf("postgres: read idempotency key: %w", err)
	}
	if status != nil {
		rec.Response = &application.StoredResponse{Status: *status, Body: body}
		if contentType != nil {
			rec.Response.ContentType = *contentType
		}
	}
	return rec, false, nil
}

// Complete saves the response for a claimed key.
func (s IdempotencyStore) Complete(ctx context.Context, actorID, key string, resp application.StoredResponse) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE platform_idempotency_key
		SET response_status = $3, response_content_type = $4, response_body = $5
		WHERE actor_id = $1 AND key = $2`,
		actorID, key, resp.Status, resp.ContentType, resp.Body)
	if err != nil {
		return fmt.Errorf("postgres: complete idempotency key: %w", err)
	}
	return nil
}

// Release deletes a claimed key.
func (s IdempotencyStore) Release(ctx context.Context, actorID, key string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM platform_idempotency_key WHERE actor_id = $1 AND key = $2`, actorID, key)
	if err != nil {
		return fmt.Errorf("postgres: release idempotency key: %w", err)
	}
	return nil
}
