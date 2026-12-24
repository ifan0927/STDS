package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

func checkRefusal(t *testing.T, rec *httptest.ResponseRecorder, status int, code domain.Code, refused bool) apigen.Problem {
	t.Helper()
	p := decodeProblem(t, rec)
	if rec.Code != status || p.Status != status || p.Code != code.ID() || p.Title != code.Message() {
		t.Fatalf("HTTP %d %s, want %d %s (%s)", rec.Code, rec.Body, status, code.ID(), code.Message())
	}
	// Check the wire representation: even null or false would violate the contract.
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	value, present := body["operationRefused"]
	if present != refused || (present && string(value) != "true") {
		t.Errorf("operationRefused = %q, want true present only when refused=%t", value, refused)
	}
	return p
}

func TestOperationRefusedHTTP(t *testing.T) {
	const taken = `{"email":"active@estate.tw","displayName":"A"}`
	for _, tc := range []struct {
		name, actor, key, body string
		status                 int
		code                   domain.Code
		refused                bool
	}{
		{"email taken", asAdmin, "key", taken, 409, domain.ErrUserEmailTaken, true},
		{"contract missing name", asAdmin, "key", `{"email":"active@estate.tw"}`, 422, domain.ErrInvalidRequest, false},
		{"invalid key", asAdmin, "a b", taken, 422, domain.ErrInvalidRequest, false},
		{"not logged in", asNone, "key", taken, 401, domain.ErrUnauthenticated, false},
		{"forbidden", asStaff, "key", taken, 403, domain.ErrForbidden, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rec := newContractServer(t).send(contractRequest{method: "POST", path: "/users", actor: tc.actor, idempotencyKey: tc.key, body: tc.body})
			checkRefusal(t, rec, tc.status, tc.code, tc.refused)
		})
	}

	t.Run("multiple fields", func(t *testing.T) {
		_, rec := newContractServer(t).send(contractRequest{
			method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "key",
			body: `{"email":"new@gmail.com","displayName":" "}`,
		})
		email, name := domain.ErrUserEmailDomainNotAllowed, domain.ErrUserNameRequired
		p := checkRefusal(t, rec, 422, email, true)
		want := []apigen.FieldError{
			{Field: "email", Code: email.ID(), Message: email.Message()},
			{Field: "displayName", Code: name.ID(), Message: name.Message()},
		}
		if p.Errors == nil || !slices.Equal(*p.Errors, want) {
			t.Errorf("body = %s, want errors %+v", rec.Body, want)
		}
	})
}

// Inject failures at the boundaries around the operation body.
type refusalStore struct {
	*memKeys
	busy                                      bool
	auditErr, saveErr, commitErr, rollbackErr error
}

func (s refusalStore) TryLock(context.Context, string, string) (bool, error) {
	return !s.busy, nil
}

func (s refusalStore) Write(context.Context, usecase.AuditEntry) error { return s.auditErr }

func (s refusalStore) Save(ctx context.Context, actorID, key string, rec usecase.IdempotencyRecord, now time.Time) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	return s.memKeys.Save(ctx, actorID, key, rec, now)
}

func (s refusalStore) InTx(ctx context.Context, fn func(context.Context) error) error {
	if err := fn(ctx); err != nil {
		if s.rollbackErr != nil {
			return errors.Join(err, s.rollbackErr)
		}
		return err
	}
	return s.commitErr
}

func TestOperationRefusedSource(t *testing.T) {
	boom := errors.New("unavailable")
	invalid := domain.New(domain.ErrInvalidRequest)
	for _, tc := range []struct {
		name    string
		store   refusalStore
		bodyErr error
		status  int
		code    domain.Code
		refused bool
	}{
		{"invalid request from body", refusalStore{}, invalid, 422, domain.ErrInvalidRequest, true},
		{"wrapped not found", refusalStore{}, fmt.Errorf("read: %w", domain.New(domain.ErrUserNotFound)), 404, domain.ErrUserNotFound, true},
		{"conflict", refusalStore{}, domain.New(domain.ErrUserEmailTaken), 409, domain.ErrUserEmailTaken, true},
		{"plain error", refusalStore{}, boom, 500, domain.ErrInternal, false},
		{"undefined code", refusalStore{}, domain.New(domain.Code{}), 500, domain.ErrInternal, false},
		{"undefined among fields", refusalStore{}, domain.Errors{invalid, domain.New(domain.Code{})}, 500, domain.ErrInternal, false},
		{"mixed kinds", refusalStore{}, domain.Errors{invalid, domain.New(domain.ErrInternal)}, 422, domain.ErrInvalidRequest, false},
		{"joined failure", refusalStore{}, errors.Join(invalid, boom), 422, domain.ErrInvalidRequest, false},
		{"rollback fails", refusalStore{rollbackErr: boom}, invalid, 422, domain.ErrInvalidRequest, false},
		{"internal", refusalStore{}, domain.New(domain.ErrInternal), 500, domain.ErrInternal, false},
		{"forbidden", refusalStore{}, domain.New(domain.ErrForbidden), 403, domain.ErrForbidden, false},
		{"unauthenticated", refusalStore{}, domain.New(domain.ErrUnauthenticated), 401, domain.ErrUnauthenticated, false},
		{"in progress", refusalStore{busy: true}, invalid, 409, domain.ErrIdempotencyInProgress, false},
		{"audit fails", refusalStore{auditErr: boom}, nil, 500, domain.ErrInternal, false},
		{"save fails", refusalStore{saveErr: boom}, nil, 500, domain.ErrInternal, false},
		{"commit fails", refusalStore{commitErr: boom}, nil, 500, domain.ErrInternal, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.store.memKeys = newMemKeys()
			deps := usecase.NewDeps(tc.store, tc.store, tc.store, time.Now)
			uc := usecase.New(deps, usecase.ActionUserCreate,
				usecase.AuditTarget(func(string, string) (string, string) { return "user", "id" }),
				func(context.Context, usecase.Call, string) (string, error) { return "id", tc.bodyErr })
			actor := usecase.Actor{UserID: "admin", Roles: []usecase.Role{usecase.RoleAdmin}}
			_, err := uc.ExecuteIdempotent(t.Context(), actor, "key", "input")
			if err == nil {
				t.Fatal("expected failure")
			}
			rec := httptest.NewRecorder()
			api.WriteProblem(rec, httptest.NewRequest("POST", "/", nil), err)
			checkRefusal(t, rec, tc.status, tc.code, tc.refused)
		})
	}
}

func TestOperationRefusedKeyScope(t *testing.T) {
	const taken = `{"email":"active@estate.tw","displayName":"A"}`
	s := newContractServer(t)
	req := contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "key",
		body: `{"email":"new@estate.tw","displayName":"A"}`}
	if _, rec := s.send(req); rec.Code != 201 {
		t.Fatalf("first create = %d %s", rec.Code, rec.Body)
	}
	req.body = taken
	_, reused := s.send(req)
	checkRefusal(t, reused, 422, domain.ErrIdempotencyKeyReused, false)

	_, update := s.send(contractRequest{method: "PUT", path: "/users/" + pendingID, actor: asAdmin, body: taken})
	checkRefusal(t, update, 409, domain.ErrUserEmailTaken, false)
}
