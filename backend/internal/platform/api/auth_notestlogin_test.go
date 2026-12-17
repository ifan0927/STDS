//go:build !testlogin

package api_test

import (
	"context"
	"net/http"
	"testing"

	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

// A session created by the test login double must not work in a build
// without it, even if such a row reaches a production database.
func TestTestProviderSessionsAreRejectedWithoutTestLoginBuild(t *testing.T) {
	h := newAuthHarness()
	u := h.store.addUser("tester@estate.tw", true, usecase.RoleAdmin)
	token := "planted-token"
	_ = h.store.CreateSession(context.Background(), sha(token), application.Session{
		UserID: u.ID, Provider: application.SessionProviderTest, Times: newTimes(h.now),
	})
	if _, ok := h.whoAmI(&http.Cookie{Name: api.SessionCookie, Value: token}); ok {
		t.Error("test-provider session accepted by a build without the testlogin tag")
	}
}
