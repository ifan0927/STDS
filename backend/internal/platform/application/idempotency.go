package application

import (
	"context"
	"time"
)

// StoredResponse is a response saved for replay under an idempotency key.
type StoredResponse struct {
	Status      int
	ContentType string
	Body        []byte
}

// IdempotencyRecord is the stored state of one key.
type IdempotencyRecord struct {
	RequestHash string
	Response    *StoredResponse // nil while the first request is in progress
}

// IdempotencyStore persists idempotency keys per actor.
type IdempotencyStore interface {
	// Claim records key as in progress for hash. If the key already exists it
	// returns the existing record and claimed=false.
	Claim(ctx context.Context, actorID, key, hash string, now time.Time) (existing IdempotencyRecord, claimed bool, err error)
	// Complete saves the response for a claimed key.
	Complete(ctx context.Context, actorID, key string, resp StoredResponse) error
	// Release deletes a claimed key so the client can retry, used when the
	// request failed with a server error.
	Release(ctx context.Context, actorID, key string) error
}
