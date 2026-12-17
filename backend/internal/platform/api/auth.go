package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

const (
	// SessionCookie holds the random session token.
	SessionCookie = "stds_session"
	// loginCookie carries state, nonce, and the PKCE verifier through the
	// round trip to the identity provider.
	loginCookie = "stds_login"
)

// ActionRoleGrant is recorded in the audit log when a role is granted.
const ActionRoleGrant usecase.Action = "platform.role.grant"

// AuthConfig is the login configuration.
type AuthConfig struct {
	BaseURL         string   // public URL of the frontend, e.g. http://localhost:4200
	AllowedDomains  []string // Workspace domains allowed to log in
	BootstrapAdmins []string // emails eligible to become the first admin; see bootstrapAdmin
}

// Auth handles login, logout, and session checks.
type Auth struct {
	Config   AuthConfig
	Provider application.IdentityProvider
	Store    application.AuthStore
	Tx       usecase.TxRunner
	Audit    usecase.AuditWriter
	Clock    func() time.Time
	Logger   *slog.Logger
	// TestSessions accepts sessions created by the test login double. It
	// has effect only in builds with the testlogin tag; server.New sets it
	// from the validated configuration.
	TestSessions bool
}

func (a *Auth) secure() bool { return strings.HasPrefix(a.Config.BaseURL, "https://") }

// Login sends the browser to the identity provider.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	state, nonce, verifier := randomToken(), randomToken(), randomToken()
	force := r.URL.Query().Get("consent") == "1"
	flag := "0"
	if force {
		flag = "1"
	}
	http.SetCookie(w, &http.Cookie{
		Name: loginCookie, Value: strings.Join([]string{state, nonce, verifier, flag}, "."),
		Path: "/auth", MaxAge: 600, HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, a.Provider.AuthURL(state, nonce, verifier, force), http.StatusFound)
}

var errNeedConsent = errors.New("refresh token missing; consent required")

// Callback completes a login started by Login.
func (a *Auth) Callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	http.SetCookie(w, &http.Cookie{Name: loginCookie, Path: "/auth", MaxAge: -1, HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode})

	c, err := r.Cookie(loginCookie)
	parts := []string{}
	if err == nil {
		parts = strings.Split(c.Value, ".")
	}
	q := r.URL.Query()
	if len(parts) != 4 || q.Get("error") != "" || q.Get("state") == "" || q.Get("state") != parts[0] {
		a.fail(w, r, nil, "login state mismatch or provider error")
		return
	}
	nonce, verifier, forced := parts[1], parts[2], parts[3] == "1"

	result, err := a.Provider.Exchange(ctx, q.Get("code"), verifier, nonce)
	if err != nil {
		a.fail(w, r, err, "code exchange failed")
		return
	}
	id := result.Identity
	if err := domain.CheckLogin(domain.LoginClaims{Email: id.Email, EmailVerified: id.EmailVerified, HostedDomain: id.HostedDomain}, a.Config.AllowedDomains); err != nil {
		a.fail(w, r, err, "login rejected")
		return
	}

	now := a.Clock().UTC()
	token := randomToken()
	err = a.Tx.InTx(ctx, func(ctx context.Context) error {
		user, err := a.Store.UpsertLoginUser(ctx, id, now)
		if err != nil {
			return err
		}
		if !user.Active {
			return domain.New(domain.ErrUserInactive)
		}
		if err := a.bootstrapAdmin(ctx, user, now); err != nil {
			return err
		}
		if result.RefreshToken != "" {
			if err := a.Store.SaveRefreshToken(ctx, user.ID, result.RefreshToken, now); err != nil {
				return err
			}
		} else if existing, err := a.Store.RefreshToken(ctx, user.ID); err != nil {
			return err
		} else if existing == "" {
			return errNeedConsent
		}
		return a.Store.CreateSession(ctx, hashToken(token), application.Session{
			UserID: user.ID, Provider: application.SessionProviderGoogle, Times: domain.NewSessionTimes(now),
		})
	})
	switch {
	case errors.Is(err, errNeedConsent) && !forced:
		http.Redirect(w, r, "/auth/login?consent=1", http.StatusFound)
		return
	case err != nil:
		a.fail(w, r, err, "login failed")
		return
	}
	a.setSessionCookie(w, token)
	http.Redirect(w, r, a.Config.BaseURL+"/", http.StatusFound)
}

func (a *Auth) bootstrapAdmin(ctx context.Context, user application.User, now time.Time) error {
	if !domain.IsBootstrapAdminEmail(user.Email, a.Config.BootstrapAdmins) {
		return nil
	}
	claimed, err := a.Store.ClaimAdminBootstrap(ctx, user.ID, now)
	if err != nil || !claimed {
		return err
	}
	if err := a.Store.GrantRole(ctx, user.ID, usecase.RoleAdmin, now); err != nil {
		return err
	}
	return a.Audit.Write(ctx, usecase.AuditEntry{
		OccurredAt: now, ActorID: "system:bootstrap", Action: ActionRoleGrant,
		TargetType: "user", TargetID: user.ID,
	})
}

// fail logs why a login failed and sends the browser to the frontend's
// login page with the error code: the domain code in err, otherwise
// platform.login_failed.
func (a *Auth) fail(w http.ResponseWriter, r *http.Request, err error, reason string) {
	code := domain.ErrLoginFailed.ID
	level := slog.LevelWarn
	if errs := domain.AsErrors(err); len(errs) > 0 {
		code = errs[0].Code.ID
	} else if err != nil && !errors.Is(err, errNeedConsent) && !isProviderError(err) {
		level = slog.LevelError
	}
	a.Logger.Log(r.Context(), level, "login failed", append([]any{"reason", reason, "code", code}, errorAttrs(r.Context(), err)...)...)
	http.Redirect(w, r, a.Config.BaseURL+"/login?error="+url.QueryEscape(code), http.StatusFound)
}

// errorAttrs describes err for the log by kind, status code, and request
// ID only. Error messages are never logged here: provider errors may
// carry response bodies, and database errors may carry personal data.
func errorAttrs(ctx context.Context, err error) []any {
	attrs := []any{"request_id", RequestID(ctx)}
	var pe application.ProviderError
	var sqlErr interface{ SQLState() string }
	switch {
	case err == nil:
		return attrs
	case errors.As(err, &pe):
		return append(attrs, "error_kind", pe.Kind(), "status", pe.Status())
	case len(domain.AsErrors(err)) > 0:
		return append(attrs, "error_kind", domain.AsErrors(err)[0].Code.ID)
	case errors.Is(err, errNeedConsent):
		return append(attrs, "error_kind", "consent_required")
	case errors.As(err, &sqlErr):
		return append(attrs, "error_kind", "db:"+sqlErr.SQLState())
	case errors.Is(err, context.DeadlineExceeded):
		return append(attrs, "error_kind", "timeout")
	case errors.Is(err, context.Canceled):
		return append(attrs, "error_kind", "canceled")
	default:
		return append(attrs, "error_kind", "internal")
	}
}

// providerRefusedRequest reports whether the provider answered with a 4xx
// status, i.e. refused the request rather than failing to answer.
func providerRefusedRequest(err error) bool {
	var pe application.ProviderError
	return errors.As(err, &pe) && pe.Status() >= 400 && pe.Status() < 500
}

func isProviderError(err error) bool {
	var pe application.ProviderError
	return errors.As(err, &pe)
}

// Logout ends the current session.
func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		s, _, ok, err := a.Store.SessionByTokenHash(r.Context(), hashToken(c.Value))
		if err == nil && ok {
			err = a.Store.RevokeSession(r.Context(), s.ID, a.Clock().UTC())
		}
		if err != nil {
			WriteProblem(w, r, err)
			return
		}
	}
	a.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// Authenticate puts the session's user into the request context as the
// actor. Requests without a usable session continue unauthenticated, and
// use cases then reject them.
func (a *Auth) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(SessionCookie)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		actor, ok, err := a.resolve(r.Context(), c.Value)
		if err != nil {
			WriteProblem(w, r, err)
			return
		}
		if !ok {
			a.clearSessionCookie(w)
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithActor(r.Context(), actor)))
	})
}

func (a *Auth) resolve(ctx context.Context, token string) (usecase.Actor, bool, error) {
	s, u, ok, err := a.Store.SessionByTokenHash(ctx, hashToken(token))
	if err != nil || !ok {
		return usecase.Actor{}, false, err
	}
	now := a.Clock().UTC()
	if s.Provider == application.SessionProviderTest && (!TestLoginCompiled || !a.TestSessions) {
		return usecase.Actor{}, false, a.Store.RevokeSession(ctx, s.ID, now)
	}
	if !u.Active {
		return usecase.Actor{}, false, a.Store.RevokeUserSessions(ctx, u.ID, now)
	}

	verified := s.Times.VerifiedAt
	switch domain.EvaluateSession(s.Times, now) {
	case domain.SessionEnded:
		return usecase.Actor{}, false, nil
	case domain.SessionNeedsVerification:
		ok, checked, err := a.verifyAccount(ctx, s, now)
		if err != nil || !ok {
			return usecase.Actor{}, false, err
		}
		if checked {
			verified = now
		}
	}
	// The session may have been revoked (e.g. by a logout) while this
	// request was waiting for Google; then it no longer authenticates.
	touched, err := a.Store.TouchSession(ctx, s.ID, now, verified)
	if err != nil || !touched {
		return usecase.Actor{}, false, err
	}
	return usecase.Actor{UserID: u.ID, Roles: u.Roles}, true, nil
}

// verifyAccount re-checks the Google account. A rejected account ends all
// of the user's sessions. While Google is temporarily unavailable the
// session continues unchecked (checked=false) and is checked again on the
// next request, but only within domain.SessionVerifyGrace of the last
// successful check; after that the session ends.
func (a *Auth) verifyAccount(ctx context.Context, s application.Session, now time.Time) (ok, checked bool, err error) {
	if s.Provider == application.SessionProviderTest {
		return true, true, nil
	}
	token, err := a.Store.RefreshToken(ctx, s.UserID)
	if err != nil {
		return false, false, err
	}
	if token == "" {
		return false, true, a.Store.RevokeUserSessions(ctx, s.UserID, now)
	}
	err = a.Provider.Verify(ctx, token)
	switch {
	case err == nil:
		return true, true, nil
	case errors.Is(err, application.ErrIdentityUnavailable) && domain.MayContinueUnverified(s.Times, now):
		level, msg := slog.LevelWarn, "google account check unavailable; will retry"
		if providerRefusedRequest(err) {
			// Not an outage: Google refused our request (e.g. a wrong client
			// secret or a rate limit), which an operator has to fix.
			level, msg = slog.LevelError, "google refused the account check request; check the OAuth client; will retry"
		}
		a.Logger.Log(ctx, level, msg, errorAttrs(ctx, err)...)
		return true, false, nil
	case errors.Is(err, application.ErrIdentityUnavailable):
		a.Logger.WarnContext(ctx, "google account unverified for too long; session ended",
			append([]any{"user_id", s.UserID}, errorAttrs(ctx, err)...)...)
		return false, false, a.Store.RevokeSession(ctx, s.ID, now)
	default:
		a.Logger.WarnContext(ctx, "google account rejected; sessions revoked",
			append([]any{"user_id", s.UserID}, errorAttrs(ctx, err)...)...)
		return false, true, a.Store.RevokeUserSessions(ctx, s.UserID, now)
	}
}

func (a *Auth) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/", MaxAge: int(domain.SessionMaxAge.Seconds()),
		HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode,
	})
}

func (a *Auth) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode})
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
