package api_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

type authHarness struct {
	auth     *api.Auth
	logs     *bytes.Buffer
	provider *fakeProvider
	store    *memAuthStore
	audit    []usecase.AuditEntry
	now      time.Time
	// last is the response to the latest whoAmI request.
	last *httptest.ResponseRecorder
}

// memTx gives the in-memory store transactions: when fn fails or panics,
// the store and the audit log return to their state before fn. A nested
// InTx undoes only its own writes, like a savepoint. The context passed to
// fn is marked, and the store and the audit log refuse writes without the
// mark, so a write outside the operation's transaction fails the test.
type memTx struct{ h *authHarness }

type memTxKey struct{}

// inMemTx returns a context that the in-memory store accepts writes from,
// for tests that put data in place directly.
func inMemTx(ctx context.Context) context.Context { return context.WithValue(ctx, memTxKey{}, true) }

var errNoTx = errors.New("write outside a transaction")

func requireTx(ctx context.Context) error {
	if ctx.Value(memTxKey{}) == nil {
		return errNoTx
	}
	return nil
}

func (tx memTx) InTx(ctx context.Context, fn func(context.Context) error) (err error) {
	store, audit := tx.h.store.snapshot(), slices.Clone(tx.h.audit)
	rollback := func() { tx.h.store.restore(store); tx.h.audit = audit }
	defer func() {
		if p := recover(); p != nil {
			rollback()
			panic(p)
		}
	}()
	if err = fn(inMemTx(ctx)); err != nil {
		rollback()
	}
	return err
}

type recordAudit struct{ h *authHarness }

func (a recordAudit) Write(ctx context.Context, e usecase.AuditEntry) error {
	if err := requireTx(ctx); err != nil {
		return err
	}
	a.h.audit = append(a.h.audit, e)
	return nil
}

// newAuthHarness builds the login handlers on in-memory fakes. configure
// may change the login configuration before the operations are built.
func newAuthHarness(configure ...func(*application.AuthConfig)) *authHarness {
	h := &authHarness{
		provider: &fakeProvider{result: application.LoginResult{
			Identity: application.Identity{
				Subject: "g-1", Email: "Boss@estate.tw", EmailVerified: true, HostedDomain: "estate.tw", Name: "Boss",
			},
			RefreshToken: "rt-1",
		}},
		store: newMemAuthStore(),
		now:   time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC),
		logs:  &bytes.Buffer{},
	}
	cfg := application.AuthConfig{
		AllowedDomains:  []string{"estate.tw"},
		BootstrapAdmins: []string{"boss@estate.tw"},
	}
	for _, c := range configure {
		c(&cfg)
	}
	deps := usecase.NewDeps(memTx{h}, recordAudit{h}, nil, func() time.Time { return h.now })
	h.auth = &api.Auth{
		App:     application.NewAuth(deps, cfg, h.provider, h.store),
		BaseURL: "http://localhost:4200",
		Logger:  slog.New(slog.NewTextHandler(h.logs, nil)),
	}
	return h
}

// acceptTestSessions is the configuration of a server that enabled the
// test login double.
func acceptTestSessions(c *application.AuthConfig) { c.TestSessions = true }

// startLogin runs Login and returns its cookies and the provider URL, which
// carries the state and the authorization code for the callback.
func (h *authHarness) startLogin(target string) ([]*http.Cookie, *url.URL) {
	rec := httptest.NewRecorder()
	h.auth.Login(rec, httptest.NewRequest(http.MethodGet, target, nil))
	loc, _ := url.Parse(rec.Header().Get("Location"))
	return rec.Result().Cookies(), loc
}

// login runs Login then Callback and returns the callback response.
func (h *authHarness) login(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	cookies, loc := h.startLogin("/auth/login")
	return h.callback(cookies, loc.Query().Get("state"), loc.Query().Get("code"))
}

func (h *authHarness) callback(cookies []*http.Cookie, state, code string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/auth/callback?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state), nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.auth.Callback(rec, req)
	return rec
}

func sessionCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == api.SessionCookie && c.MaxAge > 0 {
			return c
		}
	}
	return nil
}

// whoAmI sends a request through Authenticate and reports the actor. A
// session check that fails, rather than deciding, is a bug in the code
// under test: Authenticate then answers the request itself, and whoAmI
// panics instead of reporting "not authenticated".
func (h *authHarness) whoAmI(cookie *http.Cookie) (usecase.Actor, bool) {
	var actor usecase.Actor
	var ok, reached bool
	h.last = httptest.NewRecorder()
	h.auth.Authenticate(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		a, err := api.ActorFrom(r.Context())
		actor, ok, reached = a, err == nil, true
	})).ServeHTTP(h.last, withCookie(cookie))
	if !reached {
		panic(fmt.Sprintf("session check failed: %d %s", h.last.Code, h.last.Body))
	}
	return actor, ok
}

// clearsSessionCookie reports whether the latest whoAmI response told the
// browser to drop its session cookie.
func (h *authHarness) clearsSessionCookie() bool {
	for _, c := range h.last.Result().Cookies() {
		if c.Name == api.SessionCookie && c.MaxAge < 0 {
			return true
		}
	}
	return false
}

func withCookie(c *http.Cookie) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	if c != nil {
		req.AddCookie(c)
	}
	return req
}

// plantTestSession stores a session created by the test login double, as if
// it had reached this database, and returns its cookie and user ID.
func (h *authHarness) plantTestSession() (*http.Cookie, string) {
	u := h.store.addUser("tester@estate.tw", true, usecase.RoleAdmin)
	token := "planted-" + u.ID
	_ = h.store.CreateSession(inMemTx(context.Background()), sha(token), application.Session{
		UserID: u.ID, Provider: application.SessionProviderTest, Times: newTimes(h.now),
	})
	return &http.Cookie{Name: api.SessionCookie, Value: token}, u.ID
}

// In any build, a test-login session is refused and revoked unless the
// server enabled the test login double.
func TestTestSessionsRejectedUnlessEnabled(t *testing.T) {
	h := newAuthHarness()
	c, userID := h.plantTestSession()

	if _, ok := h.whoAmI(c); ok {
		t.Error("test-login session accepted while the double is disabled")
	}
	if n := h.store.activeSessions(userID); n != 0 {
		t.Errorf("active sessions = %d, want the planted session revoked", n)
	}
}

func TestLoginCreatesSessionAndBootstrapsAdmin(t *testing.T) {
	h := newAuthHarness()
	rec := h.login(t)

	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "http://localhost:4200/" {
		t.Fatalf("callback = %d to %q, want 302 to the frontend", rec.Code, rec.Header().Get("Location"))
	}
	c := sessionCookie(rec)
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie = %+v, want HttpOnly SameSite=Lax", c)
	}
	actor, ok := h.whoAmI(c)
	if !ok || len(actor.Roles) != 1 || actor.Roles[0] != usecase.RoleAdmin {
		t.Fatalf("actor = %+v (ok=%v), want bootstrap admin", actor, ok)
	}
	want := usecase.AuditEntry{
		OccurredAt: h.now, ActorID: "system:bootstrap", Action: usecase.ActionAdminBootstrap, TargetType: "user", TargetID: actor.UserID,
	}
	if len(h.audit) != 1 || h.audit[0] != want {
		t.Errorf("audit = %+v, want one role grant by system:bootstrap for %s", h.audit, actor.UserID)
	}
	if h.store.tokens[actor.UserID] != "rt-1" {
		t.Error("refresh token not saved")
	}
}

// The bootstrap happens once: after the first admin is deactivated and loses
// the role, the next listed person does not become admin.
func TestBootstrapHappensOnlyOnce(t *testing.T) {
	h := newAuthHarness(func(c *application.AuthConfig) {
		c.BootstrapAdmins = []string{"boss@estate.tw", "deputy@estate.tw"}
	})
	first, _ := h.whoAmI(sessionCookie(h.login(t)))
	if !slices.Contains(first.Roles, usecase.RoleAdmin) {
		t.Fatalf("first listed login: roles = %v, want admin", first.Roles)
	}
	h.store.users[first.UserID].Active = false
	h.store.users[first.UserID].Roles = nil

	h.provider.result.Identity.Subject, h.provider.result.Identity.Email = "g-2", "deputy@estate.tw"
	second, ok := h.whoAmI(sessionCookie(h.login(t)))
	if !ok || len(second.Roles) != 0 || len(h.audit) != 1 {
		t.Errorf("second listed login: roles = %v (ok=%v), audit = %+v; want no admin and one audit entry", second.Roles, ok, h.audit)
	}
}

// Only a listed email becomes the first administrator.
func TestLoginOutsideBootstrapListGrantsNothing(t *testing.T) {
	h := newAuthHarness(func(c *application.AuthConfig) { c.BootstrapAdmins = []string{"deputy@estate.tw"} })

	actor, ok := h.whoAmI(sessionCookie(h.login(t)))
	if !ok || len(actor.Roles) != 0 || len(h.audit) != 0 || h.store.bootstrapped != "" {
		t.Errorf("unlisted login: roles = %v (ok=%v), audit = %+v, bootstrap claimed by %q; want a session and nothing else",
			actor.Roles, ok, h.audit, h.store.bootstrapped)
	}
}

// noBootstrapAdmins keeps the first-administrator grant out of tests that
// count audit entries.
func noBootstrapAdmins(c *application.AuthConfig) { c.BootstrapAdmins = nil }

// firstLoginEntry is the audit entry of userID's first login.
func (h *authHarness) firstLoginEntry(userID string) usecase.AuditEntry {
	return usecase.AuditEntry{
		OccurredAt: h.now, ActorID: "system:login", Action: usecase.ActionUserFirstLogin, TargetType: "user", TargetID: userID,
	}
}

// The first login of a person an administrator added is audited and queues
// an email to the administrators, in the login's transaction; later logins
// are not first logins.
func TestFirstLoginOfPreCreatedPersonIsRecorded(t *testing.T) {
	h := newAuthHarness(noBootstrapAdmins)
	pre := h.store.addUser("boss@estate.tw", true)

	actor, ok := h.whoAmI(sessionCookie(h.login(t)))
	if !ok || actor.UserID != pre.ID {
		t.Fatalf("actor = %+v (ok=%v), want the pre-created person %s", actor, ok, pre.ID)
	}
	if len(h.audit) != 1 || h.audit[0] != h.firstLoginEntry(pre.ID) {
		t.Errorf("audit = %+v, want one first login of %s by system:login", h.audit, pre.ID)
	}
	if !slices.Equal(h.store.outbox, []string{pre.ID}) {
		t.Errorf("outbox = %v, want one email about %s", h.store.outbox, pre.ID)
	}

	if _, ok := h.whoAmI(sessionCookie(h.login(t))); !ok {
		t.Fatal("second login failed")
	}
	if len(h.audit) != 1 || len(h.store.outbox) != 1 {
		t.Errorf("after a second login: audit = %+v, outbox = %v; want nothing new", h.audit, h.store.outbox)
	}
}

// A person nobody added beforehand is created by their first login; that
// is not the first login of a pre-created person.
func TestLoginOfNewPersonIsNotRecordedAsFirstLogin(t *testing.T) {
	h := newAuthHarness(noBootstrapAdmins)
	for range 2 {
		if _, ok := h.whoAmI(sessionCookie(h.login(t))); !ok {
			t.Fatal("login failed")
		}
	}
	if len(h.audit) != 0 || len(h.store.outbox) != 0 {
		t.Errorf("audit = %+v, outbox = %v; want neither", h.audit, h.store.outbox)
	}
}

// An inactive pre-created person cannot log in, and nothing of the attempt
// is kept: no link to the Google account, audit entry, email, or session.
func TestInactivePreCreatedPersonLeavesNoTrace(t *testing.T) {
	h := newAuthHarness(noBootstrapAdmins)
	h.store.addUser("boss@estate.tw", false)

	rec := h.login(t)
	if !strings.HasSuffix(rec.Header().Get("Location"), "error=platform.user_inactive") || sessionCookie(rec) != nil {
		t.Errorf("redirect = %q, want user_inactive and no session", rec.Header().Get("Location"))
	}
	if len(h.store.subjects) != 0 || len(h.audit) != 0 || len(h.store.outbox) != 0 || len(h.store.sessions) != 0 {
		t.Errorf("links = %v, audit = %+v, outbox = %v, sessions = %d; want nothing",
			h.store.subjects, h.audit, h.store.outbox, len(h.store.sessions))
	}
}

// When the email cannot be queued the whole login rolls back, so the next
// login is still the person's first.
func TestFirstLoginRollsBackWhenTheEmailCannotBeQueued(t *testing.T) {
	h := newAuthHarness(noBootstrapAdmins)
	pre := h.store.addUser("boss@estate.tw", true)
	h.store.outboxErr = errors.New("outbox unavailable")

	rec := h.login(t)
	if !strings.HasSuffix(rec.Header().Get("Location"), "error=platform.login_failed") || sessionCookie(rec) != nil {
		t.Errorf("redirect = %q, want login_failed and no session", rec.Header().Get("Location"))
	}
	if len(h.store.subjects) != 0 || len(h.store.tokens) != 0 || len(h.audit) != 0 || len(h.store.sessions) != 0 {
		t.Errorf("links = %v, tokens = %d, audit = %+v, sessions = %d; want nothing",
			h.store.subjects, len(h.store.tokens), h.audit, len(h.store.sessions))
	}

	h.store.outboxErr = nil
	if _, ok := h.whoAmI(sessionCookie(h.login(t))); !ok {
		t.Fatal("login after the outbox recovered failed")
	}
	if len(h.audit) != 1 || h.audit[0] != h.firstLoginEntry(pre.ID) || !slices.Equal(h.store.outbox, []string{pre.ID}) {
		t.Errorf("audit = %+v, outbox = %v; want the first login of %s recorded once", h.audit, h.store.outbox, pre.ID)
	}
}

func TestCallbackRejections(t *testing.T) {
	tests := []struct {
		name  string
		setup func(h *authHarness)
		code  string
	}{
		{"other domain", func(h *authHarness) {
			h.provider.result.Identity.Email, h.provider.result.Identity.HostedDomain = "x@evil.tw", "evil.tw"
		}, "platform.login_domain_not_allowed"},
		{"unverified email", func(h *authHarness) { h.provider.result.Identity.EmailVerified = false }, "platform.login_email_unverified"},
		{"inactive user", func(h *authHarness) { h.store.addUser("boss@estate.tw", false) }, "platform.user_inactive"},
		{"provider error", func(h *authHarness) { h.provider.exchErr = errors.New("bad code") }, "platform.login_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newAuthHarness()
			tt.setup(h)
			rec := h.login(t)
			want := "http://localhost:4200/login?error=" + tt.code
			if rec.Header().Get("Location") != want || sessionCookie(rec) != nil {
				t.Errorf("redirect = %q (cookie %v), want %q and no session", rec.Header().Get("Location"), sessionCookie(rec), want)
			}
		})
	}
}

// An email from Google with a control character is refused as a failed
// login, wherever the character is: in the domain it is not reported as a
// foreign domain, and at either end it is not trimmed away. Nothing of the
// login is kept.
func TestCallbackRefusesControlCharacterInEmail(t *testing.T) {
	for _, email := range []string{"boss\x00@estate.tw", "boss@est\x00ate.tw", "\tboss@estate.tw\n"} {
		h := newAuthHarness()
		h.provider.result.Identity.Email = email
		rec := h.login(t)
		want := "http://localhost:4200/login?error=platform.login_failed"
		if rec.Header().Get("Location") != want || sessionCookie(rec) != nil {
			t.Errorf("%q: redirect = %q (cookie %v), want %q and no session", email, rec.Header().Get("Location"), sessionCookie(rec), want)
		}
		if len(h.store.users) != 0 || len(h.store.sessions) != 0 || len(h.store.tokens) != 0 || len(h.audit) != 0 || len(h.store.outbox) != 0 {
			t.Errorf("%q: users = %d, sessions = %d, tokens = %d, audit = %d, outbox = %d; want none",
				email, len(h.store.users), len(h.store.sessions), len(h.store.tokens), len(h.audit), len(h.store.outbox))
		}
	}
}

// Control characters in the Google name are removed rather than refused:
// the person still logs in.
func TestCallbackRemovesControlCharactersFromName(t *testing.T) {
	h := newAuthHarness()
	h.provider.result.Identity.Name = "Boss\x00\tChen"
	actor, ok := h.whoAmI(sessionCookie(h.login(t)))
	if !ok || h.store.users[actor.UserID].Name != "BossChen" {
		t.Errorf("logged in = %v, name = %q; want BossChen", ok, h.store.users[actor.UserID].Name)
	}
}

func TestCallbackRejectsStateMismatch(t *testing.T) {
	h := newAuthHarness()
	cookies, loc := h.startLogin("/auth/login")

	got := h.callback(cookies, "forged", loc.Query().Get("code"))
	if !strings.HasSuffix(got.Header().Get("Location"), "error=platform.login_failed") || sessionCookie(got) != nil {
		t.Errorf("forged state: redirect %q, want login_failed and no session", got.Header().Get("Location"))
	}
	if got := h.callback(nil, "anything", loc.Query().Get("code")); sessionCookie(got) != nil {
		t.Error("callback without login cookie created a session")
	}
}

// The callback redeems the code with the nonce and PKCE verifier of the
// login it belongs to: a code issued to another login does not work.
func TestCallbackRejectsCodeFromAnotherLogin(t *testing.T) {
	h := newAuthHarness()
	cookies, loc := h.startLogin("/auth/login")
	_, other := h.startLogin("/auth/login")

	got := h.callback(cookies, loc.Query().Get("state"), other.Query().Get("code"))
	if !strings.HasSuffix(got.Header().Get("Location"), "error=platform.login_failed") || sessionCookie(got) != nil {
		t.Errorf("redirect = %q, want login_failed and no session", got.Header().Get("Location"))
	}
}

// Another Google account with the same email cannot take over the user.
func TestCallbackRejectsOtherAccountWithSameEmail(t *testing.T) {
	h := newAuthHarness()
	h.login(t)
	h.provider.result.Identity.Subject = "g-other"

	got := h.login(t)
	if !strings.HasSuffix(got.Header().Get("Location"), "error=platform.login_failed") || sessionCookie(got) != nil {
		t.Errorf("redirect = %q, want login_failed and no session", got.Header().Get("Location"))
	}
}

func TestCallbackAsksForConsentWhenNoRefreshTokenIsKnown(t *testing.T) {
	h := newAuthHarness()
	h.provider.result.RefreshToken = ""

	rec := h.login(t)
	if rec.Header().Get("Location") != "/auth/login?consent=1" {
		t.Fatalf("redirect = %q, want consent retry", rec.Header().Get("Location"))
	}

	// The forced-consent round trip still yields no token: give up.
	cookies, loc := h.startLogin("/auth/login?consent=1")
	if loc.Query().Get("force") != "true" {
		t.Fatalf("consent login URL = %s, want force=true", loc)
	}
	got := h.callback(cookies, loc.Query().Get("state"), loc.Query().Get("code"))
	if !strings.HasSuffix(got.Header().Get("Location"), "error=platform.login_failed") {
		t.Errorf("redirect = %q, want login_failed", got.Header().Get("Location"))
	}
	// Both attempts rolled back: no user, role, bootstrap, or audit entry.
	if len(h.store.users) != 0 || h.store.bootstrapped != "" || len(h.audit) != 0 {
		t.Errorf("after failed logins: users = %d, bootstrapped = %q, audit = %+v; want nothing left", len(h.store.users), h.store.bootstrapped, h.audit)
	}
}

func TestSessionLifetime(t *testing.T) {
	h := newAuthHarness()
	c := sessionCookie(h.login(t))

	h.now = h.now.Add(59 * time.Minute) // needs verification; Google says fine
	if _, ok := h.whoAmI(c); !ok || h.provider.verified != 1 {
		t.Fatalf("after 59m: ok=%v verified=%d, want authenticated after one Google check", ok, h.provider.verified)
	}
	h.now = h.now.Add(10 * time.Minute) // verified 10m ago: no new check
	if _, ok := h.whoAmI(c); !ok || h.provider.verified != 1 {
		t.Fatalf("10m later: ok=%v verified=%d, want authenticated without a check", ok, h.provider.verified)
	}
	h.now = h.now.Add(61 * time.Minute) // idle too long
	if _, ok := h.whoAmI(c); ok {
		t.Error("after 61m idle: still authenticated")
	}
}

func TestSessionEndsWhenGoogleAccountIsRevoked(t *testing.T) {
	h := newAuthHarness()
	c := sessionCookie(h.login(t))
	sessionCookie(h.login(t)) // the same person on a second browser
	actor, _ := h.whoAmI(c)
	_, bystander := h.plantTestSession()

	h.now = h.now.Add(16 * time.Minute)
	h.provider.verifyErr = application.ErrIdentityRevoked
	if _, ok := h.whoAmI(c); ok {
		t.Fatal("revoked Google account: still authenticated")
	}
	if n := h.store.activeSessions(actor.UserID); n != 0 {
		t.Errorf("active sessions = %d, want both revoked", n)
	}
	if n := h.store.activeSessions(bystander); n != 1 {
		t.Errorf("another user's active sessions = %d, want 1 untouched", n)
	}
}

// Without a stored refresh token the account cannot be re-checked, so the
// user's sessions end.
func TestSessionEndsWhenRefreshTokenIsGone(t *testing.T) {
	h := newAuthHarness()
	c := sessionCookie(h.login(t))
	actor, _ := h.whoAmI(c)
	delete(h.store.tokens, actor.UserID)

	h.now = h.now.Add(16 * time.Minute)
	if _, ok := h.whoAmI(c); ok {
		t.Fatal("session continued without a refresh token to check the account with")
	}
	if n := h.store.activeSessions(actor.UserID); n != 0 {
		t.Errorf("active sessions = %d, want all revoked", n)
	}
}

func TestSessionSurvivesGoogleOutage(t *testing.T) {
	h := newAuthHarness()
	c := sessionCookie(h.login(t))

	h.now = h.now.Add(16 * time.Minute)
	h.provider.verifyErr = errGoogleDown
	if _, ok := h.whoAmI(c); !ok {
		t.Fatal("Google unreachable: session ended, want it kept")
	}
	h.provider.verifyErr = nil
	h.now = h.now.Add(time.Minute)
	if _, ok := h.whoAmI(c); !ok || h.provider.verified != 2 {
		t.Errorf("next request: ok=%v verified=%d, want a retried check", ok, h.provider.verified)
	}
}

// A request Google refuses for reasons other than the account (our client
// misconfigured, rate limited) leaves the account unknown: the session is
// kept within the grace period, and the refusal is logged as an error for
// an operator to fix.
func TestRefusedGoogleRequestKeepsSessionAndLogsError(t *testing.T) {
	for name, verifyErr := range map[string]error{
		"invalid_client": providerErr{kind: "invalid_client", status: 401, class: application.ErrIdentityUnavailable},
		"rate limited":   providerErr{kind: "rate_limit_exceeded", status: 429, class: application.ErrIdentityUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			h := newAuthHarness()
			c := sessionCookie(h.login(t))
			actor, _ := h.whoAmI(c)

			h.now = h.now.Add(16 * time.Minute)
			h.provider.verifyErr = verifyErr
			if _, ok := h.whoAmI(c); !ok {
				t.Fatal("session ended, want it kept")
			}
			if n := h.store.activeSessions(actor.UserID); n != 1 {
				t.Errorf("active sessions = %d, want 1", n)
			}
			if logs := h.logs.String(); !strings.Contains(logs, "level=ERROR") {
				t.Errorf("refused request not logged as an error:\n%s", logs)
			}
		})
	}
}

// An explicit refusal of the account, or an error the provider did not
// classify, ends all of the user's sessions.
func TestSessionEndsWhenGoogleRejectsAccount(t *testing.T) {
	for name, verifyErr := range map[string]error{
		"invalid_grant":         providerErr{kind: "invalid_grant", status: 400, class: application.ErrIdentityRevoked},
		"admin_policy_enforced": providerErr{kind: "admin_policy_enforced", status: 400, class: application.ErrIdentityRevoked},
		"unclassified error":    errors.New("unexpected"),
	} {
		t.Run(name, func(t *testing.T) {
			h := newAuthHarness()
			c := sessionCookie(h.login(t))
			actor, _ := h.whoAmI(c)

			h.now = h.now.Add(16 * time.Minute)
			h.provider.verifyErr = verifyErr
			if _, ok := h.whoAmI(c); ok {
				t.Fatal("still authenticated")
			}
			if n := h.store.activeSessions(actor.UserID); n != 0 {
				t.Errorf("active sessions = %d, want all revoked", n)
			}
		})
	}
}

// While Google is unavailable the session continues for at most an hour
// after the last successful check, then ends.
func TestGoogleOutageGraceEndsAfterOneHour(t *testing.T) {
	h := newAuthHarness()
	login := h.now // the account was verified at login
	c := sessionCookie(h.login(t))
	actor, _ := h.whoAmI(c)
	h.provider.verifyErr = errGoogleDown

	for _, at := range []time.Duration{16, 30, 45, 59} {
		h.now = login.Add(at * time.Minute)
		if _, ok := h.whoAmI(c); !ok {
			t.Fatalf("%dm after the last check: session ended, want it kept", at)
		}
	}
	h.now = login.Add(time.Hour)
	if _, ok := h.whoAmI(c); ok {
		t.Fatal("60m after the last check: still authenticated")
	}
	h.provider.verifyErr = nil
	if _, ok := h.whoAmI(c); ok || h.store.activeSessions(actor.UserID) != 0 {
		t.Error("session not ended for good after the grace period")
	}
}

// Login and Google failures are logged by kind, status, and request ID,
// never with the error message.
func TestAuthLogsOmitErrorDetails(t *testing.T) {
	h := newAuthHarness()
	h.provider.exchErr = providerErr{kind: "invalid_grant", status: 400}
	cookies, loc := h.startLogin("/auth/login")
	req := httptest.NewRequest(http.MethodGet, "/auth/callback?code=c&state="+url.QueryEscape(loc.Query().Get("state")), nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	api.AccessLog(slog.New(slog.NewTextHandler(io.Discard, nil)), http.HandlerFunc(h.auth.Callback)).ServeHTTP(rec, req)

	logs := h.logs.String()
	for _, want := range []string{"error_kind=invalid_grant", "status=400", "request_id=" + rec.Header().Get("X-Request-Id")} {
		if !strings.Contains(logs, want) {
			t.Errorf("login failure log lacks %q:\n%s", want, logs)
		}
	}

	// An error that is not the provider's own, such as a database error.
	h.provider.exchErr = errors.New("driver: " + leakedSecret)
	h.login(t)
	if logs := h.logs.String(); !strings.Contains(logs, "error_kind=internal") {
		t.Errorf("internal login failure log lacks its kind:\n%s", logs)
	}

	h.provider.exchErr = nil
	c := sessionCookie(h.login(t))
	h.now = h.now.Add(16 * time.Minute)
	h.provider.verifyErr = errGoogleDown
	h.whoAmI(c)
	h.provider.verifyErr = providerErr{kind: "admin_policy_enforced", status: 400, class: application.ErrIdentityRevoked}
	h.whoAmI(c)

	logs = h.logs.String()
	if strings.Contains(logs, leakedSecret) {
		t.Errorf("logs contain the provider error message:\n%s", logs)
	}
	for _, want := range []string{"error_kind=server_error", "status=503", "error_kind=admin_policy_enforced"} {
		if !strings.Contains(logs, want) {
			t.Errorf("Google check logs lack %q:\n%s", want, logs)
		}
	}
}

func TestDeactivatedUserLosesSession(t *testing.T) {
	h := newAuthHarness()
	c := sessionCookie(h.login(t))
	actor, _ := h.whoAmI(c)

	h.store.users[actor.UserID].Active = false
	if _, ok := h.whoAmI(c); ok {
		t.Error("deactivated user still authenticated")
	}
	if n := h.store.activeSessions(actor.UserID); n != 0 {
		t.Errorf("active sessions = %d, want all revoked", n)
	}
	if !h.clearsSessionCookie() {
		t.Error("the browser keeps the cookie of a session that no longer authenticates")
	}
}

// A deactivation that commits after a request's session check read the
// person as active, but before the check's write, wins: the deactivation
// revoked the session, so the request is not authenticated.
func TestDeactivationDuringSessionCheckWins(t *testing.T) {
	h := newAuthHarness()
	c := sessionCookie(h.login(t))
	actor, _ := h.whoAmI(c)

	read := false
	h.store.afterSessionRead = func() {
		h.store.afterSessionRead, read = nil, true
		// What the deactivation use case commits.
		h.store.users[actor.UserID].Active = false
		if err := h.store.RevokeUserSessions(inMemTx(context.Background()), actor.UserID, h.now); err != nil {
			t.Fatal(err)
		}
	}
	_, ok := h.whoAmI(c)
	if !read {
		t.Fatal("the deactivation did not run between the session check's read and its write")
	}
	if ok {
		t.Error("request authenticated after a deactivation revoked its session")
	}
}

func (h *authHarness) logout(c *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(c)
	rec := httptest.NewRecorder()
	h.auth.Logout(rec, req)
	return rec
}

// A logout that lands while another request waits for Google wins: that
// request does not get the actor.
func TestLogoutDuringGoogleCheckWins(t *testing.T) {
	h := newAuthHarness()
	c := sessionCookie(h.login(t))

	h.now = h.now.Add(16 * time.Minute)
	h.provider.onVerify = func() { h.logout(c) }
	if _, ok := h.whoAmI(c); ok {
		t.Error("request authenticated after a concurrent logout revoked its session")
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	h := newAuthHarness()
	c := sessionCookie(h.login(t))

	rec := h.logout(c)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("logout = %d, want 303", rec.Code)
	}
	if _, ok := h.whoAmI(c); ok {
		t.Error("session still valid after logout")
	}
}

// The frontend logs out with a plain HTML form: the browser follows the
// redirect to the login page and drops the session cookie.
func TestLogoutSendsBrowserToLoginPage(t *testing.T) {
	for name, loggedIn := range map[string]bool{"with a session": true, "without a session": false} {
		t.Run(name, func(t *testing.T) {
			h := newAuthHarness()
			cookie := &http.Cookie{Name: "unrelated", Value: "x"}
			if loggedIn {
				cookie = sessionCookie(h.login(t))
			}
			rec := h.logout(cookie)
			if rec.Code != http.StatusSeeOther {
				t.Errorf("logout = %d, want 303", rec.Code)
			}
			if got, want := rec.Header().Get("Location"), "http://localhost:4200/login"; got != want {
				t.Errorf("Location = %q, want %q", got, want)
			}
			cleared := false
			for _, c := range rec.Result().Cookies() {
				cleared = cleared || (c.Name == api.SessionCookie && c.MaxAge < 0)
			}
			if !cleared {
				t.Error("logout does not tell the browser to drop the session cookie")
			}
		})
	}
}
