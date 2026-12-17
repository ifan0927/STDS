//go:build testlogin

package api_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

// Positive control for TestTestSessionsRejectedUnlessEnabled: with the
// double compiled in and enabled, its sessions work.
func TestTestSessionsAcceptedWhenEnabled(t *testing.T) {
	h := newAuthHarness(acceptTestSessions)
	c, userID := h.plantTestSession()
	if actor, ok := h.whoAmI(c); !ok || actor.UserID != userID {
		t.Errorf("actor = %+v (ok=%v), want the test-login user", actor, ok)
	}
}

// The double logs in as the requested user with the requested roles, and
// marks the session as its own, so a server without the double refuses it.
func TestTestLoginCreatesAMarkedSession(t *testing.T) {
	h := newAuthHarness(acceptTestSessions)
	rec := httptest.NewRecorder()
	api.TestLoginHandler(h.auth).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/test-login",
		strings.NewReader(`{"email":"Clerk@estate.tw","name":"Clerk","roles":["admin"]}`)))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("test login = %d %s, want 204", rec.Code, rec.Body)
	}

	actor, ok := h.whoAmI(sessionCookie(rec))
	if !ok || !slices.Equal(actor.Roles, []usecase.Role{usecase.RoleAdmin}) {
		t.Errorf("actor = %+v (ok=%v), want a user with the admin role", actor, ok)
	}
	if len(h.store.sessions) != 1 || h.store.sessions[0].s.Provider != application.SessionProviderTest {
		t.Errorf("sessions = %+v, want one marked as created by the double", h.store.sessions)
	}
}
