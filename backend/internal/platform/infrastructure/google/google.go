// Package google implements application.IdentityProvider with Google's
// OpenID Connect service.
package google

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"stds/backend/internal/platform/application"
)

const issuer = "https://accounts.google.com"

// requestTimeout bounds every request to Google: discovery, key fetches,
// code exchange, and token refresh. Tests shorten it.
var requestTimeout = 10 * time.Second

// Provider talks to Google.
type Provider struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	client   *http.Client // has requestTimeout
	hd       string       // single allowed domain, passed as a login hint; empty for several
}

// Config holds the OAuth client settings.
type Config struct {
	ClientID       string
	ClientSecret   string
	RedirectURL    string // e.g. http://localhost:4200/auth/callback
	AllowedDomains []string
}

// New discovers Google's endpoints and returns a Provider.
func New(ctx context.Context, cfg Config) (*Provider, error) {
	return newProvider(ctx, cfg, issuer)
}

func newProvider(ctx context.Context, cfg Config, issuerURL string) (*Provider, error) {
	client := &http.Client{Timeout: requestTimeout}
	// The provider keeps this client for later key fetches.
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, client), issuerURL)
	if err != nil {
		return nil, classify("discover", err)
	}
	prov := &Provider{
		oauth: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     p.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier: p.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		client:   client,
	}
	if len(cfg.AllowedDomains) == 1 {
		prov.hd = cfg.AllowedDomains[0]
	}
	return prov, nil
}

// withClient makes oauth2 send its requests through the timed client.
func (p *Provider) withClient(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, p.client)
}

// AuthURL implements application.IdentityProvider.
func (p *Provider) AuthURL(state, nonce, codeVerifier string, forceConsent bool) string {
	opts := []oauth2.AuthCodeOption{
		oauth2.AccessTypeOffline,
		oidc.Nonce(nonce),
		oauth2.S256ChallengeOption(codeVerifier),
	}
	if p.hd != "" {
		opts = append(opts, oauth2.SetAuthURLParam("hd", p.hd))
	}
	if forceConsent {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "consent"))
	}
	return p.oauth.AuthCodeURL(state, opts...)
}

type claims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	HostedDomain  string `json:"hd"`
	Name          string `json:"name"`
}

// Exchange implements application.IdentityProvider.
func (p *Provider) Exchange(ctx context.Context, code, codeVerifier, nonce string) (application.LoginResult, error) {
	ctx = p.withClient(ctx)
	tok, err := p.oauth.Exchange(ctx, code, oauth2.VerifierOption(codeVerifier))
	if err != nil {
		return application.LoginResult{}, classify("exchange", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return application.LoginResult{}, &Error{Op: "exchange", kind: "missing_id_token"}
	}
	idTok, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		e := classify("verify_id_token", err)
		if e.class == nil {
			e.kind = "invalid_id_token"
		}
		return application.LoginResult{}, e
	}
	if idTok.Nonce != nonce {
		return application.LoginResult{}, &Error{Op: "verify_id_token", kind: "nonce_mismatch"}
	}
	var c claims
	if err := idTok.Claims(&c); err != nil {
		return application.LoginResult{}, &Error{Op: "verify_id_token", kind: "invalid_claims"}
	}
	return application.LoginResult{
		Identity: application.Identity{
			Subject: idTok.Subject, Email: c.Email, EmailVerified: c.EmailVerified,
			HostedDomain: c.HostedDomain, Name: c.Name,
		},
		RefreshToken: tok.RefreshToken,
	}, nil
}

// Verify implements application.IdentityProvider by refreshing the access
// token. Only answers about the account itself are a rejection
// (ErrIdentityRevoked): invalid_grant (account suspended or deleted, access
// withdrawn) and admin_policy_enforced. Every other failure leaves the
// account state unknown (ErrIdentityUnavailable): network errors, timeouts,
// 5xx, rate limits (429), our own client configuration being refused
// (invalid_client, unauthorized_client), and unreadable responses. A
// misconfigured client must not log everyone out; the caller bounds how
// long an unverified session may go on.
func (p *Provider) Verify(ctx context.Context, refreshToken string) error {
	_, err := p.oauth.TokenSource(p.withClient(ctx), &oauth2.Token{RefreshToken: refreshToken}).Token()
	if err == nil {
		return nil
	}
	e := classify("refresh", err)
	if e.class == nil {
		if accountRejections[e.kind] {
			e.class = application.ErrIdentityRevoked
		} else {
			e.class = application.ErrIdentityUnavailable
		}
	}
	return e
}

// accountRejections are the OAuth error codes with which Google refuses the
// account itself rather than the request.
var accountRejections = map[string]bool{
	"invalid_grant":         true,
	"admin_policy_enforced": true,
}

// Error is a failed call to Google. It implements application.ProviderError.
// It keeps only the operation, an error kind, and the HTTP status: Google's
// response body (which oauth2.RetrieveError carries in full) and tokens are
// dropped so they cannot reach the logs.
type Error struct {
	Op     string // discover, exchange, verify_id_token, refresh
	kind   string
	status int
	class  error // application.ErrIdentityUnavailable, ErrIdentityRevoked, or nil
}

func (e *Error) Error() string {
	return fmt.Sprintf("google: %s: %s (status %d)", e.Op, e.kind, e.status)
}

// Kind is the OAuth error code (e.g. invalid_grant) or a cause such as
// timeout or network.
func (e *Error) Kind() string { return e.kind }

// Status is Google's HTTP status, or 0 when there was no response.
func (e *Error) Status() int { return e.status }

// Unwrap exposes only the classification, never the underlying error.
func (e *Error) Unwrap() error { return e.class }

// oauthErrorCode matches OAuth error codes such as invalid_grant.
var oauthErrorCode = regexp.MustCompile(`^[a-z][a-z_]{0,63}$`)

// classify turns err into an Error. Network errors, timeouts, cancellation,
// and 5xx responses are temporary and classed ErrIdentityUnavailable;
// anything else is left unclassed for the caller to decide.
func classify(op string, err error) *Error {
	var re *oauth2.RetrieveError
	var netErr net.Error
	switch {
	case errors.As(err, &re):
		e := &Error{Op: op, kind: "http_error"}
		if oauthErrorCode.MatchString(re.ErrorCode) {
			e.kind = re.ErrorCode
		}
		if re.Response != nil {
			e.status = re.Response.StatusCode
		}
		if e.status >= 500 {
			e.class = application.ErrIdentityUnavailable
		}
		return e
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return &Error{Op: op, kind: "timeout", class: application.ErrIdentityUnavailable}
	case errors.Is(err, context.Canceled):
		return &Error{Op: op, kind: "canceled", class: application.ErrIdentityUnavailable}
	case errors.As(err, &netErr):
		return &Error{Op: op, kind: "network", class: application.ErrIdentityUnavailable}
	default:
		return &Error{Op: op, kind: "bad_response"}
	}
}
