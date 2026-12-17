package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"stds/backend/internal/apigen"
	platformapi "stds/backend/internal/platform/api"
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/server"
)

type passTx struct{}

func (passTx) InTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type nopAudit struct{}

func (nopAudit) Write(context.Context, usecase.AuditEntry) error { return nil }

type memIdempotency struct {
	mu   sync.Mutex
	recs map[string]platformapp.IdempotencyRecord
}

func (m *memIdempotency) Claim(_ context.Context, actor, key, hash string, _ time.Time) (platformapp.IdempotencyRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.recs[actor+"/"+key]; ok {
		return r, false, nil
	}
	m.recs[actor+"/"+key] = platformapp.IdempotencyRecord{RequestHash: hash}
	return platformapp.IdempotencyRecord{}, true, nil
}

func (m *memIdempotency) Complete(_ context.Context, actor, key string, resp platformapp.StoredResponse) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.recs[actor+"/"+key]
	r.Response = &resp
	m.recs[actor+"/"+key] = r
	return nil
}

func (m *memIdempotency) Release(_ context.Context, actor, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.recs, actor+"/"+key)
	return nil
}

// testActorHeader lets tests choose the actor; production login replaces it.
const testActorHeader = "X-Test-Actor"

func authenticateFromHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v := r.Header.Get(testActorHeader); v != "" {
			id, roles, _ := strings.Cut(v, ":")
			actor := usecase.Actor{UserID: id}
			if roles != "" {
				for _, role := range strings.Split(roles, ",") {
					actor.Roles = append(actor.Roles, usecase.Role(role))
				}
			}
			r = r.WithContext(platformapi.WithActor(r.Context(), actor))
		}
		next.ServeHTTP(w, r)
	})
}

type harness struct {
	handler http.Handler
	logs    *bytes.Buffer
	ready   error
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{logs: &bytes.Buffer{}}
	handler, err := server.New(server.Config{
		Logger:       slog.New(slog.NewJSONHandler(h.logs, nil)),
		Deps:         &usecase.Deps{Tx: passTx{}, Audit: nopAudit{}, Clock: time.Now},
		Idempotency:  &memIdempotency{recs: map[string]platformapp.IdempotencyRecord{}},
		Ready:        func(context.Context) error { return h.ready },
		Authenticate: authenticateFromHeader,
	})
	if err != nil {
		t.Fatal(err)
	}
	h.handler = handler
	return h
}

func (h *harness) do(method, target, actor string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if actor != "" {
		req.Header.Set(testActorHeader, actor)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) apigen.Problem {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json; body %s", ct, rec.Body)
	}
	var p apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGetMe(t *testing.T) {
	h := newHarness(t)
	rec := h.do(http.MethodGet, "/api/v1/me", "u1:admin")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	var me apigen.Me
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me.UserId != "u1" || len(me.Roles) != 1 || me.Roles[0] != "admin" {
		t.Errorf("me = %+v, want user u1 with role admin", me)
	}
	if len(me.AllowedActions) == 0 {
		t.Error("allowedActions is empty for admin")
	}
}

func TestErrorsAreProblems(t *testing.T) {
	tests := []struct {
		name, target, actor string
		status              int
		code                string
	}{
		{"not logged in", "/api/v1/me", "", http.StatusUnauthorized, "platform.unauthenticated"},
		{"no permission", "/api/v1/me", "u2:", http.StatusForbidden, "platform.forbidden"},
		{"unknown route", "/api/v1/nope", "u1:admin", http.StatusNotFound, "platform.route_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := newHarness(t).do(http.MethodGet, tt.target, tt.actor)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.status, rec.Body)
			}
			p := decodeProblem(t, rec)
			if p.Code != tt.code || p.Status != tt.status || p.Title == "" {
				t.Errorf("problem = %+v, want code %s status %d with title", p, tt.code, tt.status)
			}
			if p.Instance == nil || *p.Instance != rec.Header().Get("X-Request-Id") {
				t.Errorf("problem instance = %v, want request id %q", p.Instance, rec.Header().Get("X-Request-Id"))
			}
		})
	}
}

func TestHealth(t *testing.T) {
	h := newHarness(t)
	if rec := h.do(http.MethodGet, "/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("/healthz = %d, want 200", rec.Code)
	}
	if rec := h.do(http.MethodGet, "/readyz", ""); rec.Code != http.StatusOK {
		t.Errorf("/readyz = %d, want 200", rec.Code)
	}
	h.ready = errors.New("db down")
	if rec := h.do(http.MethodGet, "/readyz", ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/readyz with db down = %d, want 503", rec.Code)
	}
}

func TestAccessLogOmitsRequestData(t *testing.T) {
	h := newHarness(t)
	const secret = "A123456789"
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me?nationalId="+secret, strings.NewReader(`{"nationalId":"`+secret+`"}`))
	req.Header.Set(testActorHeader, "u1:admin")
	req.Header.Set("Authorization", "Bearer "+secret)
	h.handler.ServeHTTP(httptest.NewRecorder(), req)

	logs := h.logs.String()
	if strings.Contains(logs, secret) {
		t.Errorf("logs contain request data:\n%s", logs)
	}
	if !strings.Contains(logs, `"route":"GET /api/v1/me"`) {
		t.Errorf("logs lack the matched route:\n%s", logs)
	}
}
