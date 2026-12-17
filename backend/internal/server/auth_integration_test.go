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
	"os"
	"testing"
	"time"

	"stds/backend/internal/apigen"
	platformapi "stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/platform/infrastructure/secretbox"
	"stds/backend/internal/server"
)

// TestTestLoginEndToEnd logs in through the test login double against a real
// database and calls the API with the resulting session cookie.
func TestTestLoginEndToEnd(t *testing.T) {
	ctx := context.Background()
	pool, err := postgres.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	box, _ := secretbox.FromBase64(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32)))
	deps := &usecase.Deps{Tx: postgres.TxRunner{Pool: pool}, Audit: postgres.AuditWriter{Pool: pool}, Clock: time.Now}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := server.New(server.Config{
		Logger: logger, Deps: deps, Idempotency: postgres.IdempotencyStore{Pool: pool}, Ready: pool.Ping,
		Auth: &platformapi.Auth{
			Config: platformapi.AuthConfig{BaseURL: "http://localhost:4200", AllowedDomains: []string{"estate.tw"}},
			Store:  postgres.AuthStore{Pool: pool, Box: box}, Tx: deps.Tx, Audit: deps.Audit, Clock: time.Now, Logger: logger,
		},
		TestLogin: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	email := "e2e-" + time.Now().Format("150405.000000") + "@estate.tw"
	body, _ := json.Marshal(map[string]any{"email": email, "name": "E2E", "roles": []string{"admin"}})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/test-login", bytes.NewReader(body)))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("test login = %d %s", rec.Code, rec.Body)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var me apigen.Me
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &me) != nil || len(me.Roles) != 1 || me.Roles[0] != "admin" {
		t.Fatalf("GET /me = %d %s, want admin", rec.Code, rec.Body)
	}

}
