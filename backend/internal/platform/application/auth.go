package application

import (
	"context"
	"errors"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// Identity is a person as asserted by the identity provider at login.
type Identity struct {
	Subject       string // stable provider account ID
	Email         string
	EmailVerified bool
	HostedDomain  string
	Name          string
}

// LoginResult is what the identity provider returns after a successful login.
type LoginResult struct {
	Identity     Identity
	RefreshToken string // empty when the provider did not issue one this time
}

// ErrIdentityRevoked means the provider rejected the account: suspended,
// deleted, access withdrawn, or refused by an administrator policy.
var ErrIdentityRevoked = errors.New("identity provider rejected the account")

// ErrIdentityUnavailable means the provider gave no answer about the account
// (network error, timeout, server error, rate limit, our client refused, or
// an unreadable response), so the account state is unknown.
var ErrIdentityUnavailable = errors.New("identity provider temporarily unavailable")

// ProviderError is implemented by the errors an IdentityProvider returns.
// Only Kind and Status may be logged: they never contain response bodies,
// tokens, or personal data.
type ProviderError interface {
	error
	Kind() string // OAuth error code such as invalid_grant, or a cause such as timeout
	Status() int  // provider HTTP status, 0 when there was no response
}

// IdentityProvider is the external login service (Google).
type IdentityProvider interface {
	// AuthURL is where the browser goes to log in. forceConsent asks the
	// provider to issue a new refresh token.
	AuthURL(state, nonce, codeVerifier string, forceConsent bool) string
	// Exchange turns the callback code into a verified identity.
	Exchange(ctx context.Context, code, codeVerifier, nonce string) (LoginResult, error)
	// Verify checks that the account behind refreshToken is still active.
	// It returns ErrIdentityRevoked when the provider rejected the account
	// and ErrIdentityUnavailable when the account state is unknown; any
	// other error means the account must not be used.
	Verify(ctx context.Context, refreshToken string) error
}

// User is a person known to the system.
type User struct {
	ID     string
	Email  string
	Name   string
	Active bool
	Roles  []usecase.Role
}

// SessionCookieMaxAge is how long a browser keeps the session cookie: the
// longest a session can live (domain.SessionMaxAge).
const SessionCookieMaxAge = domain.SessionMaxAge

// SessionProvider records how a session was created.
type SessionProvider string

const (
	SessionProviderGoogle SessionProvider = "google"
	SessionProviderTest   SessionProvider = "test" // exists only in builds with the testlogin tag
)

// Session is a logged-in browser.
type Session struct {
	ID       string
	UserID   string
	Provider SessionProvider
	Times    domain.SessionTimes
}

// AuthStore persists users, sessions, and provider tokens. Methods use the
// transaction in ctx when there is one. Only the operations in Auth call
// it: reads while preparing, writes inside the operation's transaction.
type AuthStore interface {
	// UpsertLoginUser finds the user by provider subject, then by email (a
	// user an administrator added before their first login), or creates one
	// with no roles. It records the subject and syncs the email of a user
	// already linked to the subject. The provider's name becomes the
	// display name only of a user it creates; an existing display name is
	// managed by administrators and never overwritten. claimed reports that
	// this login linked a user an administrator added, i.e. it is that
	// person's first login. It fails with domain.ErrLoginFailed when the
	// email belongs to a user linked to another account.
	UpsertLoginUser(ctx context.Context, id Identity, now time.Time) (u User, claimed bool, err error)
	// ClaimAdminBootstrap records that userID becomes the first
	// administrator. It returns false when the bootstrap has already
	// happened, even if that administrator was later deactivated or lost the
	// role. Concurrent claims serialize: exactly one of them returns true.
	ClaimAdminBootstrap(ctx context.Context, userID string, now time.Time) (bool, error)
	GrantRole(ctx context.Context, userID string, role usecase.Role, now time.Time) error

	// QueueFirstLoginEmail queues an email telling the administrators that
	// userID, a person an administrator added, logged in for the first
	// time. Nothing sends it yet; its recipients are the administrators
	// active when it is sent.
	QueueFirstLoginEmail(ctx context.Context, userID string, now time.Time) error

	// SaveRefreshToken encrypts and stores the user's provider refresh token.
	SaveRefreshToken(ctx context.Context, userID, token string, now time.Time) error
	// RefreshToken returns the stored token, or "" when there is none.
	RefreshToken(ctx context.Context, userID string) (string, error)

	CreateSession(ctx context.Context, tokenHash []byte, s Session) error
	// SessionByTokenHash returns the session and its user; ok is false when
	// no session has this hash.
	SessionByTokenHash(ctx context.Context, tokenHash []byte) (s Session, u User, ok bool, err error)
	// TouchSession records a request at lastSeen and, when the account was
	// re-checked, the verification time. It changes nothing and returns
	// false once the session is revoked or expired, and never moves either
	// timestamp backwards (a slower concurrent request cannot undo a newer one).
	TouchSession(ctx context.Context, sessionID string, lastSeen, verified time.Time) (bool, error)
	RevokeSession(ctx context.Context, sessionID string, now time.Time) error
	RevokeUserSessions(ctx context.Context, userID string, now time.Time) error
}
