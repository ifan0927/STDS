//go:build testlogin

package server_test

import (
	"net/http"
	"testing"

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
