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

// testLogin posts body to the test login double.
func (h *authHarness) testLogin(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	api.TestLoginHandler(h.auth).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/test-login", strings.NewReader(body)))
	return rec
}

// The double logs in as the requested user with the requested roles, and
// marks the session as its own, so a server without the double refuses it.
func TestTestLoginCreatesAMarkedSession(t *testing.T) {
	h := newAuthHarness(acceptTestSessions)
	rec := h.testLogin(`{"email":"Clerk@estate.tw","name":"Clerk","roles":["admin"]}`)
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

// Like the Google login, the double refuses an inactive person, whether
// they never logged in or were deactivated after logging in, and creates no
// session.
func TestTestLoginRefusesInactivePerson(t *testing.T) {
	h := newAuthHarness(acceptTestSessions)
	h.store.addUser("never@estate.tw", false)
	if rec := h.testLogin(`{"email":"never@estate.tw"}`); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "platform.user_inactive") {
		t.Errorf("test login of an inactive pre-created person = %d %s, want 403 platform.user_inactive", rec.Code, rec.Body)
	}

	actor, _ := h.whoAmI(sessionCookie(h.testLogin(`{"email":"left@estate.tw"}`)))
	h.store.users[actor.UserID].Active = false
	rec := h.testLogin(`{"email":"left@estate.tw"}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "platform.user_inactive") || sessionCookie(rec) != nil {
		t.Errorf("test login of a deactivated person = %d %s, want 403 platform.user_inactive without a cookie", rec.Code, rec.Body)
	}
	if len(h.store.sessions) != 1 {
		t.Errorf("sessions = %d, want only the one from before the deactivation", len(h.store.sessions))
	}
}
