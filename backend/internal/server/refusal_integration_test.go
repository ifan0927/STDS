//go:build integration && testlogin

package server_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
)

type lockCheckingStore struct {
	postgres.IdempotencyStore
	tx postgres.TxRunner
}

func (s lockCheckingStore) Save(ctx context.Context, actor, key string, rec usecase.IdempotencyRecord, now time.Time) error {
	// Probe from a separate connection after the savepoint rollback.
	err := s.tx.InTx(context.Background(), func(other context.Context) error {
		locked, err := s.TryLock(other, actor, key)
		if locked {
			return errors.New("key unlocked before recording the refusal")
		}
		return err
	})
	if err != nil {
		return err
	}
	return s.IdempotencyStore.Save(ctx, actor, key, rec, now)
}

func TestRefusalLockAndRetention(t *testing.T) {
	pool := openDB(t)
	tx := postgres.TxRunner{Pool: pool}
	keys := lockCheckingStore{tx: tx}
	now := time.Now().UTC().Truncate(time.Microsecond).Add(-96 * time.Hour)
	deps := usecase.NewDeps(tx, postgres.AuditWriter{Pool: pool}, keys, func() time.Time { return now })
	service := platformapp.NewService(deps, []string{"estate.tw"}, postgres.UserStore{Pool: pool})
	jobs := platformapp.NewJobs(deps, keys)
	actor := usecase.Actor{UserID: uniqueEmail("refusal"), Roles: []usecase.Role{usecase.RoleAdmin}}
	_, err := service.CreateUser.ExecuteIdempotent(t.Context(), actor, "key", platformapp.NewUser{})
	if !usecase.OperationRefused(err) {
		t.Fatalf("expected refusal, got %v", err)
	}
	check := func(want int) {
		t.Helper()
		if _, err := jobs.PurgeIdempotencyKeys.Execute(t.Context(), struct{}{}); err != nil {
			t.Fatal(err)
		}
		got := countRows(t, pool, "SELECT count(*) FROM platform_idempotency_key WHERE actor_id = $1 AND refused", actor.UserID)
		if got != want {
			t.Fatalf("at %v found %d refusals, want %d", now, got, want)
		}
	}
	now = now.Add(24 * time.Hour)
	check(1)
	now = now.Add(time.Microsecond)
	check(0)
}

func TestExpectedUserIgnoresLoginAndLogout(t *testing.T) {
	h := newTestLoginServer(t, openDB(t), "test", true)
	body := `{"email":"` + uniqueEmail("login") + `","name":"E2E","roles":["admin"]}`
	login := httptest.NewRequest("POST", "/auth/test-login", strings.NewReader(body))
	login.Header.Set("X-Expected-User", "previous")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, login)
	if rec.Code != 204 {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	logout := httptest.NewRequest("POST", "/auth/logout", nil)
	logout.Header.Set("X-Expected-User", "previous")
	for _, cookie := range rec.Result().Cookies() {
		logout.AddCookie(cookie)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, logout)
	if rec.Code != 303 {
		t.Fatalf("logout = %d %s", rec.Code, rec.Body)
	}
}
