package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"stds/backend/internal/platform/domain"
)

// IdempotencyKeyField is the field an invalid idempotency key is reported
// under: the name of the request header that carries the key.
const IdempotencyKeyField = "Idempotency-Key"

// maxIdempotencyKeyLength matches the length check on platform_idempotency_key.key.
const maxIdempotencyKeyLength = 200

// IdempotencyRecord is the saved outcome of one successful execution with
// an idempotency key.
type IdempotencyRecord struct {
	Action      Action // which use case the key was used for; informational
	RequestHash string // SHA-256 of the action and the JSON-encoded input
	Result      []byte // JSON-encoded result
}

// IdempotencyStore keeps idempotency keys per actor. Every method must use
// the transaction in ctx and fail when there is none: a key is locked,
// read, and saved only as part of the use case's own transaction.
type IdempotencyStore interface {
	// TryLock takes the lock on (actorID, key) and holds it until the
	// transaction in ctx ends, however it ends. It returns false, without
	// waiting, when another transaction holds the lock.
	TryLock(ctx context.Context, actorID, key string) (bool, error)
	// Find returns the record saved under (actorID, key); ok is false when
	// there is none.
	Find(ctx context.Context, actorID, key string) (rec IdempotencyRecord, ok bool, err error)
	// Save stores rec under (actorID, key). It fails if the key exists.
	Save(ctx context.Context, actorID, key string, rec IdempotencyRecord, now time.Time) error
}

// idempotentCall is one execution with an idempotency key.
type idempotentCall struct {
	store   IdempotencyStore
	actorID string
	key     string
	action  Action
	hash    string
}

func newIdempotentCall(store IdempotencyStore, actor Actor, key string, action Action, in any) (*idempotentCall, error) {
	if key == "" || len(key) > maxIdempotencyKeyLength {
		return nil, domain.AtField(domain.ErrInvalidRequest, IdempotencyKeyField)
	}
	input, err := json.Marshal(in)
	if err != nil {
		return nil, fmt.Errorf("usecase: %s: encode input for idempotency: %w", action, err)
	}
	h := sha256.New()
	h.Write([]byte(action))
	h.Write([]byte{'\n'})
	h.Write(input)
	return &idempotentCall{
		store: store, actorID: actor.UserID, key: key, action: action,
		hash: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// begin locks the key and looks for an earlier result. ctx must be the
// transaction's context.
func (c *idempotentCall) begin(ctx context.Context) (saved []byte, found bool, err error) {
	if c.store == nil {
		return nil, false, errors.New("usecase: no idempotency store configured")
	}
	locked, err := c.store.TryLock(ctx, c.actorID, c.key)
	if err != nil {
		return nil, false, err
	}
	if !locked {
		return nil, false, domain.New(domain.ErrIdempotencyInProgress)
	}
	rec, ok, err := c.store.Find(ctx, c.actorID, c.key)
	if err != nil || !ok {
		return nil, false, err
	}
	// The hash covers the action, so one comparison detects both a
	// different use case and a different input.
	if rec.RequestHash != c.hash {
		return nil, false, domain.New(domain.ErrIdempotencyKeyReused)
	}
	return rec.Result, true, nil
}

// save stores result under the key and returns its saved form. ctx must be
// the transaction's context.
func (c *idempotentCall) save(ctx context.Context, result any, now time.Time) ([]byte, error) {
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("usecase: %s: encode result for idempotency: %w", c.action, err)
	}
	rec := IdempotencyRecord{Action: c.action, RequestHash: c.hash, Result: encoded}
	if err := c.store.Save(ctx, c.actorID, c.key, rec, now); err != nil {
		return nil, err
	}
	return encoded, nil
}

func decodeResult[Out any](saved []byte, out *Out) error {
	var decoded Out
	if err := json.Unmarshal(saved, &decoded); err != nil {
		return fmt.Errorf("usecase: decode saved idempotent result: %w", err)
	}
	*out = decoded
	return nil
}

// Only the keyed execution path can mark a refusal. Preserve the original
// errors for the normal Problem code, message and field mapping.
type operationRefusal struct{ error }

func (r *operationRefusal) Unwrap() error { return r.error }

// OperationRefused reports whether the operation itself refused after a
// successful key lookup found no result. A transaction error (including
// a rollback failure joined to the refusal) must not carry the signal.
func OperationRefused(err error) bool {
	_, ok := err.(*operationRefusal)
	return ok
}

// A marker belongs only to the execution that created it. Only a direct
// marker can affect the response, so leave all other wrappers intact.
func withoutOperationRefusal(err error) error {
	if refusal, ok := err.(*operationRefusal); ok {
		return refusal.Unwrap()
	}
	return err
}

func isBusinessRefusal(err error) bool {
	// AsErrors picks one branch of a joined error, which could hide an
	// infrastructure failure. Only follow single-error wrappers here.
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return false
	}
	errs := domain.AsErrors(err)
	for _, e := range errs {
		kind := e.Code.Kind()
		if !e.Code.Defined() || (kind != domain.KindInvalid && kind != domain.KindNotFound && kind != domain.KindConflict) {
			return false
		}
	}
	return len(errs) > 0
}
