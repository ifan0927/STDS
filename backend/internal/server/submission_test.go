package server_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

func TestRefusedKeyHTTP(t *testing.T) {
	s := newContractServer(t)
	req := contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "key",
		body: `{"email":"active@estate.tw","displayName":"A"}`}
	_, first := s.send(req)
	checkRefusal(t, first, 409, domain.ErrUserEmailTaken, true)
	_, same := s.send(req)
	checkRefusal(t, same, 409, domain.ErrIdempotencyKeyRefused, true)
	req.body = `{"email":"new@estate.tw","displayName":"A"}`
	_, changed := s.send(req)
	checkRefusal(t, changed, 409, domain.ErrIdempotencyKeyRefused, true)
	req.idempotencyKey = "fresh"
	if _, rec := s.send(req); rec.Code != 201 {
		t.Fatalf("fresh key = %d %s", rec.Code, rec.Body)
	}
}

func TestRefusalPersistenceFailureHTTP(t *testing.T) {
	boom := errors.New("unavailable")
	for name, store := range map[string]refusalStore{
		"save":   {saveErr: boom},
		"commit": {commitErr: boom},
	} {
		t.Run(name, func(t *testing.T) {
			store.memKeys = newMemKeys()
			deps := usecase.NewDeps(store, store, store, time.Now)
			uc := usecase.New(deps, usecase.ActionUserCreate,
				usecase.AuditTarget(func(string, string) (string, string) { return "user", "id" }),
				func(context.Context, usecase.Call, string) (string, error) {
					return "", domain.New(domain.ErrInvalidRequest)
				})
			actor := usecase.Actor{UserID: adminID, Roles: []usecase.Role{usecase.RoleAdmin}}
			_, err := uc.ExecuteIdempotent(t.Context(), actor, "key", "input")
			if !errors.Is(err, boom) {
				t.Fatalf("got %v, want persistence failure", err)
			}
			rec := httptest.NewRecorder()
			api.WriteProblem(rec, httptest.NewRequest("POST", "/", nil), err)
			checkRefusal(t, rec, 500, domain.ErrInternal, false)
		})
	}
}

func TestExpectedUserHTTP(t *testing.T) {
	s := newContractServer(t)
	send := func(method, path, body string, ids ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set(testActorHeader, asAdmin)
		for _, id := range ids {
			req.Header.Add("X-Expected-User", id)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if method == "POST" {
			req.Header.Set("Idempotency-Key", "key")
		}
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, req)
		return rec
	}
	const create = `{"email":"new@estate.tw","displayName":"A"}`
	for _, ids := range [][]string{{activeID}, {""}, {adminID, activeID}} {
		checkRefusal(t, send("POST", "/users", create, ids...), 409, domain.ErrUserChanged, false)
	}
	checkRefusal(t, send("PUT", "/users/"+pendingID, create, activeID), 409, domain.ErrUserChanged, false)
	// A different body must still be able to claim the key.
	const other = `{"email":"other@estate.tw","displayName":"B"}`
	if rec := send("POST", "/users", other, adminID); rec.Code != 201 {
		t.Fatalf("matching user = %d %s", rec.Code, rec.Body)
	}
	checkRefusal(t, send("POST", "/users", other, activeID), 409, domain.ErrUserChanged, false)
	if rec := send("POST", "/users", other); rec.Code != 201 {
		t.Fatalf("missing header = %d %s", rec.Code, rec.Body)
	}
	if rec := send("GET", "/me", "", activeID); rec.Code != 200 {
		t.Fatalf("read = %d %s", rec.Code, rec.Body)
	}
}
