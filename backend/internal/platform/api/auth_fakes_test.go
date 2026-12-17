package api_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"sync"
	"time"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

type fakeProvider struct {
	result    application.LoginResult
	exchErr   error
	verifyErr error
	verified  int
	onVerify  func() // runs while Verify "waits" for Google
}

func (p *fakeProvider) AuthURL(state, nonce, verifier string, force bool) string {
	return fmt.Sprintf("https://idp.example/auth?state=%s&force=%t", url.QueryEscape(state), force)
}

func (p *fakeProvider) Exchange(context.Context, string, string, string) (application.LoginResult, error) {
	return p.result, p.exchErr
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

// memAuthStore is an in-memory application.AuthStore.
type memAuthStore struct {
	mu       sync.Mutex
	users    map[string]*application.User // by ID
	subjects map[string]string            // subject -> user ID
	tokens   map[string]string            // user ID -> refresh token
	sessions []*memSession
	nextID   int
	// bootstrapped is the user who became the first admin, "" before that.
	bootstrapped string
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

func (m *memAuthStore) UpsertLoginUser(_ context.Context, id application.Identity, _ time.Time) (application.User, error) {
	if uid, ok := m.subjects[id.Subject]; ok {
		return *m.users[uid], nil
	}
	for _, u := range m.users {
		if u.Email == domain.NormalizeEmail(id.Email) {
			m.subjects[id.Subject] = u.ID
			return *u, nil
		}
	}
	u := m.addUser(domain.NormalizeEmail(id.Email), true)
	m.subjects[id.Subject] = u.ID
	return *u, nil
}

func (m *memAuthStore) ClaimAdminBootstrap(_ context.Context, userID string, _ time.Time) (bool, error) {
	if m.bootstrapped != "" {
		return false, nil
	}
	m.bootstrapped = userID
	return true, nil
}

func (m *memAuthStore) GrantRole(_ context.Context, userID string, role usecase.Role, _ time.Time) error {
	if u := m.users[userID]; !slices.Contains(u.Roles, role) {
		u.Roles = append(u.Roles, role)
	}
	return nil
}

func (m *memAuthStore) SaveRefreshToken(_ context.Context, userID, token string, _ time.Time) error {
	m.tokens[userID] = token
	return nil
}

func (m *memAuthStore) RefreshToken(_ context.Context, userID string) (string, error) {
	return m.tokens[userID], nil
}

func (m *memAuthStore) CreateSession(_ context.Context, hash []byte, s application.Session) error {
	m.nextID++
	s.ID = fmt.Sprintf("session-%d", m.nextID)
	m.sessions = append(m.sessions, &memSession{s: s, hash: hex.EncodeToString(hash)})
	return nil
}

func (m *memAuthStore) SessionByTokenHash(_ context.Context, hash []byte) (application.Session, application.User, bool, error) {
	for _, ms := range m.sessions {
		if ms.hash == hex.EncodeToString(hash) {
			return ms.s, *m.users[ms.s.UserID], true, nil
		}
	}
	return application.Session{}, application.User{}, false, nil
}

func (m *memAuthStore) TouchSession(_ context.Context, id string, seen, verified time.Time) (bool, error) {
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

func (m *memAuthStore) RevokeSession(_ context.Context, id string, _ time.Time) error {
	for _, ms := range m.sessions {
		if ms.s.ID == id {
			ms.s.Times.Revoked = true
		}
	}
	return nil
}

func (m *memAuthStore) RevokeUserSessions(_ context.Context, userID string, _ time.Time) error {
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

func sha(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func newTimes(now time.Time) domain.SessionTimes { return domain.NewSessionTimes(now) }
