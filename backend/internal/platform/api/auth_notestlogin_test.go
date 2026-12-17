//go:build !testlogin

package api_test

import "testing"

// A build without the testlogin tag refuses test-login sessions even if
// TestSessions is set, e.g. when such a row reaches a production database.
func TestTestSessionsRejectedWithoutTestLoginBuild(t *testing.T) {
	h := newAuthHarness()
	h.auth.TestSessions = true
	c, _ := h.plantTestSession()
	if _, ok := h.whoAmI(c); ok {
		t.Error("test-provider session accepted by a build without the testlogin tag")
	}
}
