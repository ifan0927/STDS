package api_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sync"
	"time"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// fakeProvider plays Google. Like Google, it issues an authorization code
// for each login it starts and redeems that code once, only with the nonce
// and PKCE verifier the login started with.
type fakeProvider struct {
	result    application.LoginResult
	exchErr   error
	verifyErr error
	verified  int
	onVerify  func()                  // runs while Verify "waits" for Google
	pending   map[string]pendingLogin // by authorization code
}

type pendingLogin struct{ nonce, verifier string }

// AuthURL returns the URL Google would redirect back from: it carries the
// state and the code the callback must present.
func (p *fakeProvider) AuthURL(state, nonce, verifier string, force bool) string {
	if p.pending == nil {
		p.pending = map[string]pendingLogin{}
	}
	code := "code-" + state
	p.pending[code] = pendingLogin{nonce: nonce, verifier: verifier}
	return fmt.Sprintf("https://idp.example/auth?state=%s&code=%s&force=%t", url.QueryEscape(state), url.QueryEscape(code), force)
}

func (p *fakeProvider) Exchange(_ context.Context, code, verifier, nonce string) (application.LoginResult, error) {
	if p.exchErr != nil {
		return application.LoginResult{}, p.exchErr
	}
	want, ok := p.pending[code]
	delete(p.pending, code)
	if !ok || want.nonce != nonce || want.verifier != verifier {
		return application.LoginResult{}, errors.New("fake provider: unknown code, or nonce or verifier mismatch")
	}
	return p.result, nil
}

func (p *fakeProvider) Verify(context.Context, string) error {
	p.verified++
	if p.onVerify != nil {
		p.onVerify()
	}
	return p.verifyErr
}

// leakedSecret stands for what a provider error message may carry, such as
// a full Google response body. It must never reach the logs.
const leakedSecret = "SECRET-RESPONSE-BODY"

// providerErr is an application.ProviderError whose message holds a secret.
type providerErr struct {
	kind   string
	status int
	class  error // application.ErrIdentityUnavailable, ErrIdentityRevoked, or nil
}

func (e providerErr) Error() string { return "provider response: " + leakedSecret }
func (e providerErr) Kind() string  { return e.kind }
func (e providerErr) Status() int   { return e.status }
func (e providerErr) Unwrap() error { return e.class }

var errGoogleDown = providerErr{kind: "server_error", status: 503, class: application.ErrIdentityUnavailable}

type memSession struct {
	s    application.Session
	hash string
}

// memAuthStore is an in-memory application.AuthStore. Its writes need a
// context from memTx, so they fail outside an operation's transaction.
type memAuthStore struct {
	mu       sync.Mutex
	users    map[string]*application.User // by ID
	subjects map[string]string            // subject -> user ID
	tokens   map[string]string            // user ID -> refresh token
	sessions []*memSession
	nextID   int
	// bootstrapped is the user who became the first admin, "" before that.
	bootstrapped string
	// outbox holds the queued first-login emails, by user ID.
	outbox []string
	// outboxErr, when set, makes queueing an email fail.
	outboxErr error
	// afterSessionRead, when set, runs after SessionByTokenHash has read a
	// session, before it returns: what happens there commits between a
	// session check's read and its write.
	afterSessionRead func()
}

func newMemAuthStore() *memAuthStore {
	return &memAuthStore{users: map[string]*application.User{}, subjects: map[string]string{}, tokens: map[string]string{}}
}

func (m *memAuthStore) addUser(email string, active bool, roles ...usecase.Role) *application.User {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	u := &application.User{ID: fmt.Sprintf("user-%d", m.nextID), Email: email, Active: active, Roles: roles}
	m.users[u.ID] = u
	return u
}

// UpsertLoginUser matches PostgreSQL: by subject, then a user with this
// email not yet linked to a Google account (a claim), then a new user; a
// user linked to another account cannot be taken over.
func (m *memAuthStore) UpsertLoginUser(ctx context.Context, id application.Identity, _ time.Time) (application.User, bool, error) {
	if err := requireTx(ctx); err != nil {
		return application.User{}, false, err
	}
	if uid, ok := m.subjects[id.Subject]; ok {
		return *m.users[uid], false, nil
	}
	for _, u := range m.users {
		if u.Email != domain.NormalizeEmail(id.Email) {
			continue
		}
		for _, linked := range m.subjects {
			if linked == u.ID {
				return application.User{}, false, domain.New(domain.ErrLoginFailed)
			}
		}
		m.subjects[id.Subject] = u.ID
		return *u, true, nil
	}
	u := m.addUser(domain.NormalizeEmail(id.Email), true)
	u.Name = id.Name // only a created user takes the provider's name
	m.subjects[id.Subject] = u.ID
	return *u, false, nil
}

func (m *memAuthStore) ClaimAdminBootstrap(ctx context.Context, userID string, _ time.Time) (bool, error) {
	if err := requireTx(ctx); err != nil {
		return false, err
	}
	if m.bootstrapped != "" {
		return false, nil
	}
	m.bootstrapped = userID
	return true, nil
}

func (m *memAuthStore) GrantRole(ctx context.Context, userID string, role usecase.Role, _ time.Time) error {
	if err := requireTx(ctx); err != nil {
		return err
	}
	if u := m.users[userID]; !slices.Contains(u.Roles, role) {
		u.Roles = append(u.Roles, role)
	}
	return nil
}

func (m *memAuthStore) QueueFirstLoginEmail(ctx context.Context, userID string, _ time.Time) error {
	if err := requireTx(ctx); err != nil {
		return err
	}
	if m.outboxErr != nil {
		return m.outboxErr
	}
	m.outbox = append(m.outbox, userID)
	return nil
}

func (m *memAuthStore) SaveRefreshToken(ctx context.Context, userID, token string, _ time.Time) error {
	if err := requireTx(ctx); err != nil {
		return err
	}
	m.tokens[userID] = token
	return nil
}

func (m *memAuthStore) RefreshToken(_ context.Context, userID string) (string, error) {
	return m.tokens[userID], nil
}

func (m *memAuthStore) CreateSession(ctx context.Context, hash []byte, s application.Session) error {
	if err := requireTx(ctx); err != nil {
		return err
	}
	m.nextID++
	s.ID = fmt.Sprintf("session-%d", m.nextID)
	m.sessions = append(m.sessions, &memSession{s: s, hash: hex.EncodeToString(hash)})
	return nil
}

func (m *memAuthStore) SessionByTokenHash(_ context.Context, hash []byte) (application.Session, application.User, bool, error) {
	for _, ms := range m.sessions {
		if ms.hash == hex.EncodeToString(hash) {
			s, u := ms.s, *m.users[ms.s.UserID]
			if m.afterSessionRead != nil {
				m.afterSessionRead()
			}
			return s, u, true, nil
		}
	}
	return application.Session{}, application.User{}, false, nil
}

func (m *memAuthStore) TouchSession(ctx context.Context, id string, seen, verified time.Time) (bool, error) {
	if err := requireTx(ctx); err != nil {
		return false, err
	}
	for _, ms := range m.sessions {
		if ms.s.ID != id || ms.s.Times.Revoked || !seen.Before(ms.s.Times.ExpiresAt) {
			continue
		}
		t := &ms.s.Times
		t.LastSeenAt, t.VerifiedAt = later(t.LastSeenAt, seen), later(t.VerifiedAt, verified)
		return true, nil
	}
	return false, nil
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func (m *memAuthStore) RevokeSession(ctx context.Context, id string, _ time.Time) error {
	if err := requireTx(ctx); err != nil {
		return err
	}
	for _, ms := range m.sessions {
		if ms.s.ID == id {
			ms.s.Times.Revoked = true
		}
	}
	return nil
}

func (m *memAuthStore) RevokeUserSessions(ctx context.Context, userID string, _ time.Time) error {
	if err := requireTx(ctx); err != nil {
		return err
	}
	for _, ms := range m.sessions {
		if ms.s.UserID == userID {
			ms.s.Times.Revoked = true
		}
	}
	return nil
}

func (m *memAuthStore) activeSessions(userID string) int {
	n := 0
	for _, ms := range m.sessions {
		if ms.s.UserID == userID && !ms.s.Times.Revoked {
			n++
		}
	}
	return n
}

// memSnapshot is a deep copy of the store's state, for rollback.
type memSnapshot struct {
	users        map[string]application.User
	subjects     map[string]string
	tokens       map[string]string
	sessions     []memSession
	nextID       int
	bootstrapped string
	outbox       []string
}

func (m *memAuthStore) snapshot() memSnapshot {
	s := memSnapshot{
		users: map[string]application.User{}, subjects: maps.Clone(m.subjects), tokens: maps.Clone(m.tokens),
		nextID: m.nextID, bootstrapped: m.bootstrapped, outbox: slices.Clone(m.outbox),
	}
	for id, u := range m.users {
		c := *u
		c.Roles = slices.Clone(u.Roles)
		s.users[id] = c
	}
	for _, ms := range m.sessions {
		s.sessions = append(s.sessions, *ms)
	}
	return s
}

func (m *memAuthStore) restore(s memSnapshot) {
	m.users = map[string]*application.User{}
	for id, u := range s.users {
		m.users[id] = &u
	}
	m.subjects, m.tokens, m.nextID, m.bootstrapped, m.outbox = s.subjects, s.tokens, s.nextID, s.bootstrapped, s.outbox
	m.sessions = nil
	for _, ms := range s.sessions {
		m.sessions = append(m.sessions, &ms)
	}
}

func sha(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func newTimes(now time.Time) domain.SessionTimes { return domain.NewSessionTimes(now) }
