//go:build !testlogin

package server_test

import (
	"testing"

	"stds/backend/internal/server"
)

// Production binaries are built without the testlogin tag, so enabling the
// test login double must fail in every environment.
func TestTestLoginCannotBeEnabledWithoutTag(t *testing.T) {
	for _, env := range []string{"production", "development", "test", ""} {
		if err := server.CheckTestLogin(env, true); err == nil {
			t.Errorf("CheckTestLogin(%q, true) = nil, want error", env)
		}
	}
	if err := server.CheckTestLogin("production", false); err != nil {
		t.Errorf("disabled test login: %v", err)
	}
}

// Startup goes through server.New, which must apply CheckTestLogin.
func TestServerRefusesTestLoginWithoutTag(t *testing.T) {
	for _, env := range []string{"production", "development", "test"} {
		if _, err := server.New(authConfig(&testSessionStore{}, env, true)); err == nil {
			t.Errorf("server.New(APP_ENV=%q, TestLogin) = nil error, want refusal", env)
		}
	}
}
