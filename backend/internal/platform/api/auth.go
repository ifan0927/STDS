package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/domain"
)

const (
	// SessionCookie holds the random session token.
	SessionCookie = "stds_session"
	// loginCookie carries state, nonce, and the PKCE verifier through the
	// round trip to the identity provider.
	loginCookie = "stds_login"
)

// Auth is the HTTP side of login, logout, and session checks: cookies,
// redirects, and log lines. Every decision and every write is made by the
// operations in App.
type Auth struct {
	App     *application.Auth
	BaseURL string // public URL of the frontend, e.g. http://localhost:4200
	Logger  *slog.Logger
}

func (a *Auth) secure() bool { return strings.HasPrefix(a.BaseURL, "https://") }

// Login sends the browser to the identity provider.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("consent") == "1"
	start, err := a.App.BeginLogin.Execute(r.Context(), force)
	if err != nil {
		a.fail(w, r, err, "login could not start")
		return
	}
	flag := "0"
	if force {
		flag = "1"
	}
	http.SetCookie(w, &http.Cookie{
		Name: loginCookie, Value: strings.Join([]string{start.State, start.Nonce, start.Verifier, flag}, "."),
		Path: "/auth", MaxAge: 600, HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, start.URL, http.StatusFound)
}

// Callback completes a login started by Login.
func (a *Auth) Callback(w http.ResponseWriter, r *http.Request) {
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

	token, err := a.App.CompleteLogin.Execute(r.Context(), application.LoginCallback{
		Code: q.Get("code"), Nonce: nonce, Verifier: verifier,
	})
	switch {
	case errors.Is(err, application.ErrConsentRequired) && !forced:
		http.Redirect(w, r, "/auth/login?consent=1", http.StatusFound)
		return
	case err != nil:
		a.fail(w, r, err, "login failed")
		return
	}
	a.setSessionCookie(w, token)
	http.Redirect(w, r, a.BaseURL+"/", http.StatusFound)
}

// fail logs why a login failed and sends the browser to the frontend's
// login page with the error code: the domain code in err, otherwise
// platform.login_failed.
func (a *Auth) fail(w http.ResponseWriter, r *http.Request, err error, reason string) {
	code := domain.ErrLoginFailed.ID()
	level := slog.LevelWarn
	if errs := domain.AsErrors(err); len(errs) > 0 {
		code = errs[0].Code.ID()
	} else if err != nil && !errors.Is(err, application.ErrConsentRequired) && !isProviderError(err) {
		level = slog.LevelError
	}
	a.Logger.Log(r.Context(), level, "login failed", append([]any{"reason", reason, "code", code}, errorAttrs(r.Context(), err)...)...)
	http.Redirect(w, r, a.BaseURL+"/login?error="+url.QueryEscape(code), http.StatusFound)
}

// providerError is how an identity provider's errors describe themselves
// (application.ProviderError). Only the kind and status may be logged.
type providerError = interface {
	Kind() string
	Status() int
}

// errorAttrs describes err for the log by kind, status code, and request
// ID only. Error messages are never logged here: provider errors may
// carry response bodies, and database errors may carry personal data.
func errorAttrs(ctx context.Context, err error) []any {
	attrs := []any{"request_id", RequestID(ctx)}
	var pe providerError
	var sqlErr interface{ SQLState() string }
	switch {
	case err == nil:
		return attrs
	case errors.As(err, &pe):
		return append(attrs, "error_kind", pe.Kind(), "status", pe.Status())
	case len(domain.AsErrors(err)) > 0:
		return append(attrs, "error_kind", domain.AsErrors(err)[0].Code.ID())
	case errors.Is(err, application.ErrConsentRequired):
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

func isProviderError(err error) bool {
	var pe providerError
	return errors.As(err, &pe)
}

// Logout ends the current session and sends the browser to the frontend's
// login page. The frontend logs out with a plain HTML form, so the answer
// is a redirect the browser follows: 303 turns the POST into a GET.
func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		if _, err := a.App.EndSession.Execute(r.Context(), c.Value); err != nil {
			WriteProblem(w, r, err)
			return
		}
	}
	a.clearSessionCookie(w)
	http.Redirect(w, r, a.BaseURL+"/login", http.StatusSeeOther)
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
		check, err := a.App.ResolveSession.Execute(r.Context(), c.Value)
		if err != nil {
			WriteProblem(w, r, err)
			return
		}
		if n := check.Notice; n != nil {
			attrs := errorAttrs(r.Context(), n.Cause)
			if n.UserID != "" {
				attrs = append([]any{"user_id", n.UserID}, attrs...)
			}
			a.Logger.Log(r.Context(), n.Level, n.Message, attrs...)
		}
		if !check.Authenticated {
			a.clearSessionCookie(w)
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithActor(r.Context(), check.Actor)))
	})
}

func (a *Auth) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/", MaxAge: int(application.SessionCookieMaxAge.Seconds()),
		HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode,
	})
}

func (a *Auth) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode})
}
