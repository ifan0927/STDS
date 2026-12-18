//go:build integration && testlogin

package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/application/usecase"
)

// uniqueEmail returns an email no other test run uses.
func uniqueEmail(prefix string) string {
	return prefix + "-" + time.Now().UTC().Format("150405.000000000") + "@estate.tw"
}

// apiRequest is a request to /api/v1 with the cookies; body, when set, is
// JSON.
func apiRequest(cookies []*http.Cookie, method, path, body string) *http.Request {
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return req
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// preCreate adds a person through the API as the administrator logged in
// with admin and returns the person's ID.
func preCreate(t *testing.T, h http.Handler, admin []*http.Cookie, email string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "displayName": "預先建立"})
	req := apiRequest(admin, http.MethodPost, "/users", string(body))
	req.Header.Set("Idempotency-Key", email)
	rec := serve(h, req)
	var u apigen.User
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &u) != nil {
		t.Fatalf("create %s = %d %s, want 201", email, rec.Code, rec.Body)
	}
	return u.Id.String()
}

// userID returns the ID of the person logged in with cookies.
func userID(t *testing.T, h http.Handler, cookies []*http.Cookie) string {
	t.Helper()
	rec := getMe(h, cookies)
	var me apigen.Me
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &me) != nil {
		t.Fatalf("GET /me = %d %s, want 200", rec.Code, rec.Body)
	}
	return me.UserId
}

// countRows runs a count(*) query and fails the test on error.
func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// firstLogins returns how many first-login audit entries and queued emails
// the database holds about userID.
func firstLogins(t *testing.T, pool *pgxpool.Pool, userID string) (audits, emails int) {
	t.Helper()
	audits = countRows(t, pool, `
		SELECT count(*) FROM platform_audit_log
		WHERE actor_id = 'system:login' AND action = $1 AND target_type = 'user' AND target_id = $2`,
		string(usecase.ActionUserFirstLogin), userID)
	emails = countRows(t, pool, `
		SELECT count(*) FROM platform_email_outbox
		WHERE kind = 'user_first_login' AND user_id = $1 AND sent_at IS NULL`, userID)
	return audits, emails
}

// The first login of a person an administrator added through the API is
// audited and queues an email to the administrators; later logins, and the
// login that created the administrator, are not such first logins.
func TestFirstLoginOfPreCreatedPersonIsRecorded(t *testing.T) {
	pool := openDB(t)
	h := newTestLoginServer(t, pool, "test", true)
	admin := testLogin(t, h, uniqueEmail("admin"))
	email := uniqueEmail("pre")
	personID := preCreate(t, h, admin, email)

	for range 2 {
		testLoginAs(t, h, email)
	}
	if audits, emails := firstLogins(t, pool, personID); audits != 1 || emails != 1 {
		t.Errorf("first-login audit entries = %d, queued emails = %d; want 1 and 1", audits, emails)
	}

	if audits, emails := firstLogins(t, pool, userID(t, h, admin)); audits != 0 || emails != 0 {
		t.Errorf("for a person created by their own login: audit entries = %d, emails = %d; want none", audits, emails)
	}
}
