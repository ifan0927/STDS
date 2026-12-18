//go:build testlogin

package api_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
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

// The double grants only roles that exist: an unknown one, once stored,
// would break every response that lists roles. It refuses the login
// without creating anything.
func TestTestLoginRefusesUnknownRole(t *testing.T) {
	h := newAuthHarness(acceptTestSessions)
	rec := h.testLogin(`{"email":"boss@estate.tw","roles":["admin","boss"]}`)
	var p apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != http.StatusUnprocessableEntity ||
		p.Errors == nil || len(*p.Errors) != 1 || (*p.Errors)[0].Code != "platform.role_unknown" || (*p.Errors)[0].Field != "roles[1]" {
		t.Errorf("test login with an unknown role = %d %s, want 422 platform.role_unknown at roles[1]", rec.Code, rec.Body)
	}
	if len(h.store.users) != 0 || len(h.store.sessions) != 0 || sessionCookie(rec) != nil {
		t.Errorf("users = %d, sessions = %d, cookie = %v; want none", len(h.store.users), len(h.store.sessions), sessionCookie(rec))
	}
}

// Like the Google login, the double refuses an email with a control
// character without creating anything, and removes control characters
// from the name.
func TestTestLoginControlCharacters(t *testing.T) {
	h := newAuthHarness(acceptTestSessions)
	rec := h.testLogin(`{"email":"clerk\u0000@estate.tw","name":"Clerk"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "platform.login_failed") {
		t.Errorf("test login with NUL in the email = %d %s, want 422 platform.login_failed", rec.Code, rec.Body)
	}
	if len(h.store.users) != 0 || len(h.store.sessions) != 0 || sessionCookie(rec) != nil {
		t.Errorf("users = %d, sessions = %d, cookie = %v; want none", len(h.store.users), len(h.store.sessions), sessionCookie(rec))
	}

	actor, ok := h.whoAmI(sessionCookie(h.testLogin(`{"email":"clerk@estate.tw","name":"Clerk\u0000\tChen"}`)))
	if !ok || h.store.users[actor.UserID].Name != "ClerkChen" {
		t.Errorf("logged in = %v, name = %q; want ClerkChen", ok, h.store.users[actor.UserID].Name)
	}
}

// The double checks the email as it was sent, before trimming it: a
// pre-created person is not claimed through an email with a tab or a
// newline around it, and nothing of the login is kept.
func TestTestLoginRefusesControlCharacterAroundEmail(t *testing.T) {
	h := newAuthHarness(acceptTestSessions)
	pre := h.store.addUser("clerk@estate.tw", true)
	rec := h.testLogin(`{"email":"\tclerk@estate.tw\n","name":"Clerk","roles":["admin"]}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "platform.login_failed") {
		t.Errorf("test login with a tab and a newline around the email = %d %s, want 422 platform.login_failed", rec.Code, rec.Body)
	}
	if sessionCookie(rec) != nil || len(h.store.sessions) != 0 || len(h.audit) != 0 || len(h.store.outbox) != 0 {
		t.Errorf("cookie = %v, sessions = %d, audit = %+v, outbox = %v; want none",
			sessionCookie(rec), len(h.store.sessions), h.audit, h.store.outbox)
	}
	if len(h.store.users) != 1 || len(h.store.subjects) != 0 || len(h.store.users[pre.ID].Roles) != 0 {
		t.Errorf("users = %d, links = %v, roles = %v; want only %s, still pending, without roles",
			len(h.store.users), h.store.subjects, h.store.users[pre.ID].Roles, pre.ID)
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

// The double records the first login of a person an administrator added
// like the Google login does, in its own transaction: when the email cannot
// be queued, nothing of the login is kept.
func TestTestLoginRecordsFirstLoginOfPreCreatedPerson(t *testing.T) {
	h := newAuthHarness(acceptTestSessions)
	pre := h.store.addUser("new@estate.tw", true)
	login := `{"email":"new@estate.tw","roles":["admin"]}`

	h.store.outboxErr = errors.New("outbox unavailable")
	if rec := h.testLogin(login); rec.Code != http.StatusInternalServerError {
		t.Errorf("test login with the outbox down = %d %s, want 500", rec.Code, rec.Body)
	}
	if len(h.store.subjects) != 0 || len(h.store.users[pre.ID].Roles) != 0 || len(h.audit) != 0 || len(h.store.sessions) != 0 {
		t.Errorf("links = %v, roles = %v, audit = %+v, sessions = %d; want nothing",
			h.store.subjects, h.store.users[pre.ID].Roles, h.audit, len(h.store.sessions))
	}

	h.store.outboxErr = nil
	for _, body := range []string{login, login, `{"email":"brand-new@estate.tw"}`} {
		if rec := h.testLogin(body); rec.Code != http.StatusNoContent {
			t.Fatalf("test login %s = %d %s, want 204", body, rec.Code, rec.Body)
		}
	}
	if len(h.audit) != 1 || h.audit[0] != h.firstLoginEntry(pre.ID) || !slices.Equal(h.store.outbox, []string{pre.ID}) {
		t.Errorf("audit = %+v, outbox = %v; want only the first login of %s", h.audit, h.store.outbox, pre.ID)
	}
}
