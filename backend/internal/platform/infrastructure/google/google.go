// Package google implements application.IdentityProvider with Google's
// OpenID Connect service.
package google

import (
	"context"
	"errors"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"stds/backend/internal/platform/application"
)

const issuer = "https://accounts.google.com"

// Provider talks to Google.
type Provider struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	hd       string // single allowed domain, passed as a login hint; empty for several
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
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("google: discover provider: %w", err)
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
	}
	if len(cfg.AllowedDomains) == 1 {
		prov.hd = cfg.AllowedDomains[0]
	}
	return prov, nil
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
	tok, err := p.oauth.Exchange(ctx, code, oauth2.VerifierOption(codeVerifier))
	if err != nil {
		return application.LoginResult{}, fmt.Errorf("google: exchange code: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return application.LoginResult{}, errors.New("google: token response has no id_token")
	}
	idTok, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		return application.LoginResult{}, fmt.Errorf("google: verify id_token: %w", err)
	}
	if idTok.Nonce != nonce {
		return application.LoginResult{}, errors.New("google: id_token nonce mismatch")
	}
	var c claims
	if err := idTok.Claims(&c); err != nil {
		return application.LoginResult{}, fmt.Errorf("google: read claims: %w", err)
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
// token. Google answers invalid_grant once the account is suspended or
// deleted, or the user withdrew access.
func (p *Provider) Verify(ctx context.Context, refreshToken string) error {
	_, err := p.oauth.TokenSource(ctx, &oauth2.Token{RefreshToken: refreshToken}).Token()
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && re.ErrorCode == "invalid_grant" {
		return application.ErrIdentityRevoked
	}
	return err
}
