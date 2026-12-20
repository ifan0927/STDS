package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// ErrConsentRequired means the provider issued no refresh token and none is
// stored for the user: the login must be repeated with forced consent.
// Nothing from the failed login is kept.
var ErrConsentRequired = errors.New("refresh token missing; consent required")

// AuthConfig is the login configuration.
type AuthConfig struct {
	AllowedDomains  []string // Workspace domains allowed to log in
	BootstrapAdmins []string // emails eligible to become the first admin
	// TestSessions accepts sessions created by the test login double. It
	// has effect only in builds with the testlogin tag; the server sets it
	// from the validated configuration.
	TestSessions bool
}

// LoginStart is what the browser needs to start a login: where to go, and
// the values that must come back with the callback.
type LoginStart struct {
	URL      string
	State    string
	Nonce    string
	Verifier string // PKCE code verifier
}

// LoginCallback is what the identity provider sent back, with the nonce and
// verifier of the login it belongs to.
type LoginCallback struct {
	Code     string
	Nonce    string
	Verifier string
}

// SessionCheck is the outcome of checking a session token.
type SessionCheck struct {
	Actor         usecase.Actor
	Authenticated bool
	Notice        *SessionNotice // set when the account check is worth a log line
}

// SessionNotice describes an account check that did not simply succeed.
type SessionNotice struct {
	Level   slog.Level
	Message string
	UserID  string
	// Cause is the provider's error. Log only its kind and status: the
	// message may carry a response body.
	Cause error
}

// Auth exposes the login and session operations. They run before or
// without a logged-in actor, so they are exempt operations (see
// usecase.NewExempt), not permission-checked use cases.
type Auth struct {
	// BeginLogin returns where to send the browser; its input asks the
	// provider to issue a new refresh token.
	BeginLogin usecase.Exempt[bool, LoginStart]
	// CompleteLogin turns the provider's callback into a session and
	// returns the session token. It fails with ErrConsentRequired or a
	// login error code.
	CompleteLogin usecase.Exempt[LoginCallback, string]
	// ResolveSession checks a session token and records the request.
	ResolveSession usecase.Exempt[string, SessionCheck]
	// EndSession revokes the session of a session token.
	EndSession usecase.Exempt[string, struct{}]
	// TestLogin is the test login double; empty unless built with the
	// testlogin tag.
	TestLogin TestLogin
}

// NewAuth builds the login and session operations.
func NewAuth(deps *usecase.Deps, cfg AuthConfig, provider IdentityProvider, store AuthStore) *Auth {
	f := &authFlows{cfg: cfg, provider: provider, store: store}
	f.bootstrap = usecase.NewExempt(deps, usecase.ActionAdminBootstrap,
		auditLoginUser(), usecase.NoPrepare[User], f.grantBootstrapAdmin)
	f.firstLogin = usecase.NewExempt(deps, usecase.ActionUserFirstLogin,
		auditLoginUser(), usecase.NoPrepare[User], f.recordFirstLogin)
	return &Auth{
		BeginLogin: usecase.NewExempt(deps, usecase.ActionLoginBegin,
			usecase.NoAudit[bool, LoginStart](), usecase.NoPrepare[bool], f.beginLogin),
		CompleteLogin: usecase.NewExempt(deps, usecase.ActionLoginComplete,
			usecase.NoAudit[LoginCallback, string](), f.exchangeCode, f.createSession),
		ResolveSession: usecase.NewExempt(deps, usecase.ActionSessionResolve,
			usecase.NoAudit[string, SessionCheck](), f.checkSession, f.applySessionPlan),
		EndSession: usecase.NewExempt(deps, usecase.ActionSessionEnd,
			usecase.NoAudit[string, struct{}](), usecase.NoPrepare[string], f.endSession),
		TestLogin: newTestLogin(deps, f),
	}
}

// auditLoginUser audits a system operation of a login, with the person who
// logged in as the target.
func auditLoginUser() usecase.Audit[User, struct{}] {
	return usecase.AuditTarget(func(u User, _ struct{}) (string, string) { return "user", u.ID })
}

// authFlows holds the bodies of the operations in Auth.
type authFlows struct {
	cfg      AuthConfig
	provider IdentityProvider
	store    AuthStore
	// bootstrap grants the first administrator. It is a system operation
	// run inside the login's transaction.
	bootstrap usecase.Exempt[User, struct{}]
	// firstLogin records the first login of a person an administrator
	// added. It is a system operation run inside the login's transaction.
	firstLogin usecase.Exempt[User, struct{}]
}

func (f *authFlows) beginLogin(_ context.Context, _ usecase.Call, forceConsent bool) (LoginStart, error) {
	s := LoginStart{State: randomToken(), Nonce: randomToken(), Verifier: randomToken()}
	s.URL = f.provider.AuthURL(s.State, s.Nonce, s.Verifier, forceConsent)
	return s, nil
}

// exchangeCode asks the provider who logged in and applies the login rules.
// It runs before the login's transaction.
func (f *authFlows) exchangeCode(ctx context.Context, _ usecase.Call, in LoginCallback) (LoginResult, error) {
	result, err := f.provider.Exchange(ctx, in.Code, in.Verifier, in.Nonce)
	if err != nil {
		return LoginResult{}, err
	}
	id := result.Identity
	// An email with a control character is refused as a failed login
	// before the domain rules look at it, so it does not read as a
	// foreign domain.
	if err := domain.CheckLoginEmail(id.Email); err != nil {
		return LoginResult{}, err
	}
	claims := domain.LoginClaims{Email: id.Email, EmailVerified: id.EmailVerified, HostedDomain: id.HostedDomain}
	if err := domain.CheckLogin(claims, f.cfg.AllowedDomains); err != nil {
		return LoginResult{}, err
	}
	return result, nil
}

// createSession records the login in one transaction: the user, the first
// login of a person an administrator added, the first administrator if this
// is the bootstrap, the refresh token, the session.
func (f *authFlows) createSession(ctx context.Context, c usecase.Call, result LoginResult) (string, error) {
	user, err := f.loginUser(ctx, result.Identity, c.Now)
	if err != nil {
		return "", err
	}
	if domain.IsBootstrapAdminEmail(user.Email, f.cfg.BootstrapAdmins) {
		if _, err := f.bootstrap.Execute(ctx, user); err != nil && !errors.Is(err, errBootstrapDone) {
			return "", err
		}
	}
	if result.RefreshToken != "" {
		if err := f.store.SaveRefreshToken(ctx, user.ID, result.RefreshToken, c.Now); err != nil {
			return "", err
		}
	} else if existing, err := f.store.RefreshToken(ctx, user.ID); err != nil {
		return "", err
	} else if existing == "" {
		return "", ErrConsentRequired
	}
	token := randomToken()
	err = f.store.CreateSession(ctx, hashToken(token), Session{
		UserID: user.ID, Provider: SessionProviderGoogle, Times: domain.NewSessionTimes(c.Now),
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// loginUser finds or creates the user who logs in, refuses an inactive
// one, and records the first login of a person an administrator added.
// Both the Google login and the test login double come through here, so
// the email and name they supply are checked and cleaned here, before
// anything is written.
func (f *authFlows) loginUser(ctx context.Context, id Identity, now time.Time) (User, error) {
	if err := domain.CheckLoginEmail(id.Email); err != nil {
		return User{}, err
	}
	id.Name = domain.CleanLoginName(id.Name)
	user, claimed, err := f.store.UpsertLoginUser(ctx, id, now)
	if err != nil {
		return User{}, err
	}
	if !user.Active {
		return User{}, domain.New(domain.ErrUserInactive)
	}
	if claimed {
		if _, err := f.firstLogin.Execute(ctx, user); err != nil {
			return User{}, err
		}
	}
	return user, nil
}

// recordFirstLogin queues the email that tells the administrators about
// the first login. The framework audits it as system:login.
func (f *authFlows) recordFirstLogin(ctx context.Context, c usecase.Call, user User) (struct{}, error) {
	return struct{}{}, f.store.QueueFirstLoginEmail(ctx, user.ID, c.Now)
}

// errBootstrapDone ends grantBootstrapAdmin without a grant or an audit
// entry when the first administrator was already created.
var errBootstrapDone = errors.New("admin bootstrap already happened")

// grantBootstrapAdmin makes user the first administrator, once per
// database. The framework audits the grant as system:bootstrap.
func (f *authFlows) grantBootstrapAdmin(ctx context.Context, c usecase.Call, user User) (struct{}, error) {
	claimed, err := f.store.ClaimAdminBootstrap(ctx, user.ID, c.Now)
	if err != nil {
		return struct{}{}, err
	}
	if !claimed {
		return struct{}{}, errBootstrapDone
	}
	return struct{}{}, f.store.GrantRole(ctx, user.ID, usecase.RoleAdmin, c.Now)
}

// sessionPlan is what checkSession decided; applySessionPlan carries out
// its one write.
type sessionPlan struct {
	notice        *SessionNotice
	revokeSession string // session ID to revoke
	revokeUser    string // user ID whose sessions are all revoked
	touch         *sessionTouch
}

// sessionTouch keeps a session alive for the actor it authenticates.
type sessionTouch struct {
	sessionID string
	verified  time.Time
	actor     usecase.Actor
}

// checkSession reads the session and, when due, re-checks the Google
// account. It runs before the transaction, so no transaction stays open
// while waiting for Google.
func (f *authFlows) checkSession(ctx context.Context, c usecase.Call, token string) (sessionPlan, error) {
	s, u, ok, err := f.store.SessionByTokenHash(ctx, hashToken(token))
	if err != nil || !ok {
		return sessionPlan{}, err
	}
	if s.Provider == SessionProviderTest && (!TestLoginCompiled || !f.cfg.TestSessions) {
		return sessionPlan{revokeSession: s.ID}, nil
	}
	if !u.Active {
		return sessionPlan{revokeUser: u.ID}, nil
	}
	keep := sessionPlan{touch: &sessionTouch{
		sessionID: s.ID, verified: s.Times.VerifiedAt, actor: usecase.Actor{UserID: u.ID, Roles: u.Roles},
	}}
	switch domain.EvaluateSession(s.Times, c.Now) {
	case domain.SessionValid:
		return keep, nil
	case domain.SessionEnded:
		return sessionPlan{}, nil
	case domain.SessionNeedsVerification:
		return f.verifyAccount(ctx, s, c.Now, keep)
	}
	return keep, nil
}

// verifyAccount re-checks the Google account. A rejected account ends all
// of the user's sessions. While Google is temporarily unavailable the
// session continues unchecked and is checked again on the next request, but
// only within domain.SessionVerifyGrace of the last successful check; after
// that the session ends.
func (f *authFlows) verifyAccount(ctx context.Context, s Session, now time.Time, keep sessionPlan) (sessionPlan, error) {
	if s.Provider == SessionProviderTest {
		keep.touch.verified = now
		return keep, nil
	}
	token, err := f.store.RefreshToken(ctx, s.UserID)
	if err != nil {
		return sessionPlan{}, err
	}
	if token == "" {
		return sessionPlan{revokeUser: s.UserID}, nil
	}
	err = f.provider.Verify(ctx, token)
	switch {
	case err == nil:
		keep.touch.verified = now
		return keep, nil
	case errors.Is(err, ErrIdentityUnavailable) && domain.MayContinueUnverified(s.Times, now):
		keep.notice = &SessionNotice{Level: slog.LevelWarn, Message: "google account check unavailable; will retry", Cause: err}
		if providerRefusedRequest(err) {
			// Not an outage: Google refused our request (e.g. a wrong client
			// secret or a rate limit), which an operator has to fix.
			keep.notice.Level = slog.LevelError
			keep.notice.Message = "google refused the account check request; check the OAuth client; will retry"
		}
		return keep, nil
	case errors.Is(err, ErrIdentityUnavailable):
		return sessionPlan{revokeSession: s.ID, notice: &SessionNotice{
			Level: slog.LevelWarn, Message: "google account unverified for too long; session ended", UserID: s.UserID, Cause: err,
		}}, nil
	default:
		return sessionPlan{revokeUser: s.UserID, notice: &SessionNotice{
			Level: slog.LevelWarn, Message: "google account rejected; sessions revoked", UserID: s.UserID, Cause: err,
		}}, nil
	}
}

// providerRefusedRequest reports whether the provider answered with a 4xx
// status, i.e. refused the request rather than failing to answer.
func providerRefusedRequest(err error) bool {
	var pe ProviderError
	return errors.As(err, &pe) && pe.Status() >= 400 && pe.Status() < 500
}

func (f *authFlows) applySessionPlan(ctx context.Context, c usecase.Call, p sessionPlan) (SessionCheck, error) {
	out := SessionCheck{Notice: p.notice}
	switch {
	case p.revokeSession != "":
		return out, f.store.RevokeSession(ctx, p.revokeSession, c.Now)
	case p.revokeUser != "":
		return out, f.store.RevokeUserSessions(ctx, p.revokeUser, c.Now)
	case p.touch == nil:
		return out, nil
	}
	// The session may have been revoked (e.g. by a logout) while this
	// request was waiting for Google; then it no longer authenticates.
	touched, err := f.store.TouchSession(ctx, p.touch.sessionID, c.Now, p.touch.verified)
	if err != nil || !touched {
		return out, err
	}
	out.Actor, out.Authenticated = p.touch.actor, true
	return out, nil
}

func (f *authFlows) endSession(ctx context.Context, c usecase.Call, token string) (struct{}, error) {
	s, _, ok, err := f.store.SessionByTokenHash(ctx, hashToken(token))
	if err == nil && ok {
		err = f.store.RevokeSession(ctx, s.ID, c.Now)
	}
	return struct{}{}, err
}

func randomToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
