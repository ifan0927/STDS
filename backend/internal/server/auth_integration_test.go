//go:build integration && testlogin

package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/platform/infrastructure/secretbox"
	"stds/backend/internal/server"
)

// newTestLoginServer builds a server on pool with the given environment.
func newTestLoginServer(t *testing.T, pool *pgxpool.Pool, appEnv string, testLogin bool) http.Handler {
	t.Helper()
	box, _ := secretbox.FromBase64(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32)))
	handler, err := server.New(server.Config{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Deps:           usecase.NewDeps(postgres.TxRunner{Pool: pool}, postgres.AuditWriter{Pool: pool}, postgres.IdempotencyStore{}, time.Now),
		Ready:          pool.Ping,
		AllowedDomains: []string{"estate.tw"},
		Facilities:     sampleFacilities{},
		Parties:        sampleParties{},
		Properties:     sampleProperties{},
		Rooms:          sampleRooms{},
		Leases:         sampleLeases{},
		Users:          postgres.UserStore{Pool: pool},
		Login: &server.LoginConfig{
			BaseURL:  "http://localhost:4200",
			Provider: codeProvider{},
			Store:    postgres.AuthStore{Pool: pool, Box: box},
		},
		AppEnv: appEnv, TestLogin: testLogin,
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

// testLogin logs in through the test login double as an administrator and
// returns the cookies.
func testLogin(t *testing.T, h http.Handler, email string) []*http.Cookie {
	t.Helper()
	return testLoginAs(t, h, email, "admin")
}

// testLoginAs logs in through the test login double with roles and returns
// the cookies.
func testLoginAs(t *testing.T, h http.Handler, email string, roles ...string) []*http.Cookie {
	t.Helper()
	rec := postTestLogin(h, email, roles...)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("test login = %d %s", rec.Code, rec.Body)
	}
	return rec.Result().Cookies()
}

func postTestLogin(h http.Handler, email string, roles ...string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]any{"email": email, "name": "E2E", "roles": roles})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/test-login", bytes.NewReader(body)))
	return rec
}

func getMe(h http.Handler, cookies []*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestTestLoginEndToEnd logs in through the test login double against a real
// database and calls the API with the resulting session cookie.
func TestTestLoginEndToEnd(t *testing.T) {
	h := newTestLoginServer(t, openDB(t), "test", true)
	cookies := testLogin(t, h, "e2e-"+time.Now().Format("150405.000000")+"@estate.tw")

	rec := getMe(h, cookies)
	var me apigen.Me
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &me) != nil || len(me.Roles) != 1 || me.Roles[0] != "admin" {
		t.Fatalf("GET /me = %d %s, want admin", rec.Code, rec.Body)
	}
}

// A testlogin build started with the production configuration must refuse
// a test-login session already in its database.
func TestProductionConfigRefusesTestSessionInDatabase(t *testing.T) {
	pool := openDB(t)
	email := "prod-" + time.Now().Format("150405.000000") + "@estate.tw"
	cookies := testLogin(t, newTestLoginServer(t, pool, "test", true), email)

	prod := newTestLoginServer(t, pool, "production", false)
	if rec := getMe(prod, cookies); rec.Code != http.StatusUnauthorized {
		t.Fatalf("production GET /me with a test-login session = %d %s, want 401", rec.Code, rec.Body)
	}
	var revoked bool
	if err := pool.QueryRow(context.Background(), `
		SELECT revoked_at IS NOT NULL FROM platform_session s JOIN platform_user u ON u.id = s.user_id
		WHERE u.email = $1 AND s.provider = 'test'`, email).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if !revoked {
		t.Error("test-login session not revoked by the production server")
	}
}
