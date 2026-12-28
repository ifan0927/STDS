//go:build integration

package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/platform/infrastructure/secretbox"
	"stds/backend/internal/server"
)

// codeProvider stands in for Google: the authorization code is the email of
// the person logging in.
type codeProvider struct{}

func (codeProvider) AuthURL(state, _, _ string, _ bool) string {
	return "https://idp.example/auth?state=" + url.QueryEscape(state)
}

func (codeProvider) Exchange(_ context.Context, code, _, _ string) (application.LoginResult, error) {
	return application.LoginResult{
		Identity: application.Identity{
			Subject: "sub-" + code, Email: code, EmailVerified: true, HostedDomain: "estate.tw", Name: code,
		},
		RefreshToken: "rt-" + code,
	}, nil
}

func (codeProvider) Verify(context.Context, string) error { return nil }

func openDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := postgres.Open(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newLoginServer(t *testing.T, pool *pgxpool.Pool, bootstrapAdmins []string) http.Handler {
	t.Helper()
	box, err := secretbox.FromBase64(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32)))
	if err != nil {
		t.Fatal(err)
	}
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
			BaseURL: "http://localhost:4200", BootstrapAdmins: bootstrapAdmins,
			Provider: codeProvider{}, Store: postgres.AuthStore{Pool: pool, Box: box},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

type pendingLogin struct {
	cookies []*http.Cookie
	state   string
}

func beginLogin(t *testing.T, h http.Handler) pendingLogin {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || loc.Query().Get("state") == "" {
		t.Fatalf("login redirect = %q, want a provider URL with state", rec.Header().Get("Location"))
	}
	return pendingLogin{cookies: rec.Result().Cookies(), state: loc.Query().Get("state")}
}

func finishLogin(h http.Handler, p pendingLogin, email string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/auth/callback?code="+url.QueryEscape(email)+"&state="+url.QueryEscape(p.state), nil)
	for _, c := range p.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// adminIDs returns the IDs of the users with these emails who hold admin.
func adminIDs(t *testing.T, pool *pgxpool.Pool, emails []string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT u.id::text FROM platform_user u JOIN platform_user_role r ON r.user_id = u.id
		WHERE r.role = 'admin' AND u.email = ANY($1)`, emails)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

// Several listed people logging in for the first time at the same moment
// must yield exactly one administrator, and the bootstrap must not happen
// again after that administrator is deactivated and loses the role.
func TestBootstrapAdminIsGrantedOnceUnderConcurrentLogins(t *testing.T) {
	ctx := context.Background()
	pool := openDB(t)
	// The completion record is a database-wide singleton. This is the only
	// test that creates it; clear it so the test can run again on the same
	// database.
	if _, err := pool.Exec(ctx, `DELETE FROM platform_admin_bootstrap`); err != nil {
		t.Fatal(err)
	}
	run := time.Now().UTC().Format("150405.000000000")
	emails := make([]string, 6)
	for i := range emails {
		emails[i] = fmt.Sprintf("boot%d-%s@estate.tw", i, run)
	}
	h := newLoginServer(t, pool, emails)

	racers := emails[:5]
	pending := make([]pendingLogin, len(racers))
	for i := range racers {
		pending[i] = beginLogin(t, h)
	}
	results := make([]*httptest.ResponseRecorder, len(racers))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, email := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i] = finishLogin(h, pending[i], email)
		}()
	}
	close(start)
	wg.Wait()
	for i, rec := range results {
		if rec.Header().Get("Location") != "http://localhost:4200/" {
			t.Fatalf("login %d redirected to %q, want the frontend", i, rec.Header().Get("Location"))
		}
	}

	admins := adminIDs(t, pool, emails)
	if len(admins) != 1 {
		t.Fatalf("admins after concurrent first logins = %v, want exactly one", admins)
	}
	var recorded string
	var grants int
	if err := pool.QueryRow(ctx, `SELECT user_id::text FROM platform_admin_bootstrap`).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM platform_audit_log
		WHERE actor_id = 'system:bootstrap' AND action = $1 AND target_id = $2`,
		string(usecase.ActionAdminBootstrap), admins[0]).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if recorded != admins[0] || grants != 1 {
		t.Errorf("bootstrap record = %s, grant audit entries = %d; want %s and 1", recorded, grants, admins[0])
	}

	if _, err := pool.Exec(ctx, `UPDATE platform_user SET is_active = false WHERE id = $1`, admins[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM platform_user_role WHERE user_id = $1`, admins[0]); err != nil {
		t.Fatal(err)
	}
	if rec := finishLogin(h, beginLogin(t, h), emails[5]); rec.Header().Get("Location") != "http://localhost:4200/" {
		t.Fatalf("next listed login redirected to %q", rec.Header().Get("Location"))
	}
	if admins := adminIDs(t, pool, emails); len(admins) != 0 {
		t.Errorf("admins after the first was removed = %v, want none: the bootstrap happens once", admins)
	}
}
