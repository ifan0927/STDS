//go:build testlogin

package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/server"
)

// Even in a testlogin build, only development and test may enable it.
func TestTestLoginOnlyInDevelopmentAndTest(t *testing.T) {
	for env, wantErr := range map[string]bool{
		"development": false, "test": false,
		"production": true, "staging": true, "": true, "Production": true,
	} {
		if err := server.CheckTestLogin(env, true); (err != nil) != wantErr {
			t.Errorf("CheckTestLogin(%q, true) = %v, want error=%v", env, err, wantErr)
		}
	}
}

// Startup goes through server.New, which must apply CheckTestLogin.
func TestServerRefusesTestLoginOutsideDevelopmentAndTest(t *testing.T) {
	for _, env := range []string{"production", "staging", ""} {
		if _, err := server.New(authConfig(&testSessionStore{}, env, true)); err == nil {
			t.Errorf("server.New(APP_ENV=%q, TestLogin) = nil error, want refusal", env)
		}
	}
}

// Positive control for TestProductionConfigRefusesExistingTestSession.
func TestTestConfigAcceptsTestSession(t *testing.T) {
	store := &testSessionStore{}
	h, err := server.New(authConfig(store, "test", true))
	if err != nil {
		t.Fatal(err)
	}
	if code := getMeWithSession(h); code != http.StatusOK || store.revoked {
		t.Errorf("GET /me = %d (revoked=%v), want 200 with the session kept", code, store.revoked)
	}
}

// End-to-end tests run the test login double without Google: the server
// starts, does not offer the Google login, and accepts test sessions.
func TestTestLoginRunsWithoutGoogle(t *testing.T) {
	store := &testSessionStore{}
	cfg := authConfig(store, "test", true)
	cfg.Login.Provider = nil
	h, err := server.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/auth/login", "/auth/callback"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404 without Google", target, rec.Code)
		}
	}
	if code := getMeWithSession(h); code != http.StatusOK || store.revoked {
		t.Errorf("GET /me = %d (revoked=%v), want 200 with the session kept", code, store.revoked)
	}
}

// googleSessionStore holds a Google session that is due for its account
// check.
type googleSessionStore struct {
	testSessionStore
	revokedUser bool
}

func (s *googleSessionStore) SessionByTokenHash(context.Context, []byte) (platformapp.Session, platformapp.User, bool, error) {
	times := domain.NewSessionTimes(time.Now().UTC().Add(-20 * time.Minute))
	times.LastSeenAt = time.Now().UTC()
	return platformapp.Session{ID: "s1", UserID: "u1", Provider: platformapp.SessionProviderGoogle, Times: times},
		platformapp.User{ID: "u1", Active: true, Roles: []usecase.Role{usecase.RoleAdmin}}, true, nil
}

func (s *googleSessionStore) RefreshToken(context.Context, string) (string, error) {
	return "refresh", nil
}

func (s *googleSessionStore) RevokeUserSessions(context.Context, string, time.Time) error {
	s.revokedUser = true
	return nil
}

// Without Google a Google session already in the database cannot be
// checked: it is treated as Google being unavailable (kept within the grace
// period), not as a rejected account, and the server does not crash.
func TestServerWithoutGoogleKeepsGoogleSessionsWithinGrace(t *testing.T) {
	store := &googleSessionStore{}
	cfg := authConfig(store, "test", true)
	cfg.Login.Provider = nil
	h, err := server.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if code := getMeWithSession(h); code != http.StatusOK || store.revoked || store.revokedUser {
		t.Errorf("GET /me = %d (revoked=%v, user revoked=%v), want 200 with the session kept",
			code, store.revoked, store.revokedUser)
	}
}
