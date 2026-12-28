package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	platformapi "stds/backend/internal/platform/api"
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/server"
)

// testSessionStore holds one session created by the test login double.
// Methods the tests do not reach panic through the nil embedded interface.
type testSessionStore struct {
	platformapp.AuthStore
	revoked bool
}

func (s *testSessionStore) SessionByTokenHash(context.Context, []byte) (platformapp.Session, platformapp.User, bool, error) {
	return platformapp.Session{
			ID: "s1", UserID: "u1", Provider: platformapp.SessionProviderTest, Times: domain.NewSessionTimes(time.Now().UTC()),
		},
		platformapp.User{ID: "u1", Active: true, Roles: []usecase.Role{usecase.RoleAdmin}}, true, nil
}

func (s *testSessionStore) RevokeSession(context.Context, string, time.Time) error {
	s.revoked = true
	return nil
}

func (s *testSessionStore) TouchSession(context.Context, string, time.Time, time.Time) (bool, error) {
	return true, nil
}

// googleStub stands in for Google. These tests never reach it; a call
// panics through the nil embedded interface.
type googleStub struct{ platformapp.IdentityProvider }

// authConfig returns a server configuration whose login reads sessions from
// store. Whether test-login sessions are accepted is decided by server.New
// from testLogin alone; the caller has no other way to set it.
func authConfig(store platformapp.AuthStore, appEnv string, testLogin bool) server.Config {
	return server.Config{
		Facilities: sampleFacilities{},
		Parties:    sampleParties{},
		Properties: sampleProperties{},
		Rooms:      sampleRooms{},
		Leases:     sampleLeases{},

		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Deps:   usecase.NewDeps(passTx{}, nopAudit{}, nil, time.Now),
		Users:  newMemUsers(platformapp.UserRecord{ID: "u1", Email: "u1@estate.tw", Active: true, LoggedIn: true}),
		Ready:  func(context.Context) error { return nil },
		Login:  &server.LoginConfig{BaseURL: "http://localhost:4200", Provider: googleStub{}, Store: store},
		AppEnv: appEnv, TestLogin: testLogin,
	}
}

func getMeWithSession(h http.Handler) int {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: platformapi.SessionCookie, Value: "token"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// A server started with the production configuration (test login double
// disabled) refuses and revokes a test-login session already in its
// database, in builds with and without the testlogin tag.
func TestProductionConfigRefusesExistingTestSession(t *testing.T) {
	store := &testSessionStore{}
	h, err := server.New(authConfig(store, "production", false))
	if err != nil {
		t.Fatal(err)
	}
	if code := getMeWithSession(h); code != http.StatusUnauthorized {
		t.Errorf("GET /me with a test-login session = %d, want 401", code)
	}
	if !store.revoked {
		t.Error("test-login session not revoked")
	}
}

// Only the test login double may run without Google (end-to-end tests); a
// server that logs people in through Google must have it.
func TestServerRefusesLoginWithoutGoogle(t *testing.T) {
	cfg := authConfig(&testSessionStore{}, "production", false)
	cfg.Login.Provider = nil
	if _, err := server.New(cfg); err == nil {
		t.Error("server.New without an identity provider or test login = nil error, want refusal")
	}
}
