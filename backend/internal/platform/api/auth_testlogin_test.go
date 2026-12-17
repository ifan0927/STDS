//go:build testlogin

package api_test

import "testing"

// Positive control for TestTestSessionsRejectedUnlessEnabled: with the
// double compiled in and enabled, its sessions work.
func TestTestSessionsAcceptedWhenEnabled(t *testing.T) {
	h := newAuthHarness()
	h.auth.TestSessions = true
	c, userID := h.plantTestSession()
	if actor, ok := h.whoAmI(c); !ok || actor.UserID != userID {
		t.Errorf("actor = %+v (ok=%v), want the test-login user", actor, ok)
	}
}
