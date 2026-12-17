package google

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"stds/backend/internal/platform/application"
)

// fakeGoogle serves OIDC discovery and delegates the token endpoint.
func fakeGoogle(t *testing.T, discovery, token http.HandlerFunc) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		if discovery != nil {
			discovery(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer": srv.URL, "authorization_endpoint": srv.URL + "/auth",
			"token_endpoint": srv.URL + "/token", "jwks_uri": srv.URL + "/jwks",
		})
	})
	mux.HandleFunc("/token", token)
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func respond(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

// hang answers only after the client gives up (or after 3s). It drains the
// body first: only then does the server notice the client hanging up.
func hang(_ http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	select {
	case <-r.Context().Done():
	case <-time.After(3 * time.Second):
	}
}

func newTestProvider(t *testing.T, srv *httptest.Server) *Provider {
	t.Helper()
	p, err := newProvider(context.Background(), Config{ClientID: "client", ClientSecret: "secret"}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVerifyClassifiesGoogleResponses(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   error // nil means the account is fine
		kind   string
	}{
		{"refreshed", 200, `{"access_token":"at","token_type":"Bearer","expires_in":3600}`, nil, ""},
		{"account gone", 400, `{"error":"invalid_grant"}`, application.ErrIdentityRevoked, "invalid_grant"},
		{"admin policy", 400, `{"error":"admin_policy_enforced"}`, application.ErrIdentityRevoked, "admin_policy_enforced"},
		{"client misconfigured", 401, `{"error":"invalid_client"}`, application.ErrIdentityUnavailable, "invalid_client"},
		{"client not authorized", 400, `{"error":"unauthorized_client"}`, application.ErrIdentityUnavailable, "unauthorized_client"},
		{"rate limited", 429, `{"error":"rate_limit_exceeded"}`, application.ErrIdentityUnavailable, "rate_limit_exceeded"},
		{"unknown error code", 400, `{"error":"invalid_request"}`, application.ErrIdentityUnavailable, "invalid_request"},
		{"unreadable 4xx", 400, `<html>bad</html>`, application.ErrIdentityUnavailable, "http_error"},
		{"server error", 500, `{"error":"internal_failure"}`, application.ErrIdentityUnavailable, "internal_failure"},
		{"unavailable, not JSON", 503, `<html>down</html>`, application.ErrIdentityUnavailable, "http_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestProvider(t, fakeGoogle(t, nil, respond(tt.status, tt.body)))
			err := p.Verify(context.Background(), "rt")
			if tt.want == nil {
				if err != nil {
					t.Fatalf("Verify() = %v, want nil", err)
				}
				return
			}
			var pe application.ProviderError
			if !errors.Is(err, tt.want) || !errors.As(err, &pe) || pe.Kind() != tt.kind || pe.Status() != tt.status {
				t.Errorf("Verify() = %v, want %v with kind %q and status %d", err, tt.want, tt.kind, tt.status)
			}
		})
	}
}

func TestVerifyTreatsNetworkErrorsAsTemporary(t *testing.T) {
	srv := fakeGoogle(t, nil, respond(200, `{}`))
	p := newTestProvider(t, srv)
	srv.Close()
	if err := p.Verify(context.Background(), "rt"); !errors.Is(err, application.ErrIdentityUnavailable) {
		t.Errorf("Verify() with Google unreachable = %v, want ErrIdentityUnavailable", err)
	}
}

// Google's response body may hold details that must not reach the logs, so
// the error neither prints it nor exposes the oauth2 error that holds it.
func TestErrorsOmitGoogleResponseBody(t *testing.T) {
	const secret = "SECRET-DESCRIPTION"
	body := `{"error":"admin_policy_enforced","error_description":"` + secret + `"}`
	p := newTestProvider(t, fakeGoogle(t, nil, respond(400, body)))

	for name, err := range map[string]error{
		"refresh":  p.Verify(context.Background(), "rt-SECRET"),
		"exchange": exchangeErr(p),
	} {
		var re *oauth2.RetrieveError
		if err == nil || strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "rt-SECRET") || errors.As(err, &re) {
			t.Errorf("%s error = %v; want one without the response body or the oauth2 error", name, err)
		}
	}
}

func exchangeErr(p *Provider) error {
	_, err := p.Exchange(context.Background(), "code", "verifier", "nonce")
	return err
}

func TestRequestsToGoogleTimeOut(t *testing.T) {
	saved := requestTimeout
	requestTimeout = 100 * time.Millisecond
	t.Cleanup(func() { requestTimeout = saved })

	within := func(t *testing.T, name string, fn func() error) error {
		t.Helper()
		start := time.Now()
		err := fn()
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Errorf("%s took %v, want it cut off by the request timeout", name, elapsed)
		}
		return err
	}

	_ = within(t, "discovery", func() error {
		_, err := newProvider(context.Background(), Config{ClientID: "client"}, fakeGoogle(t, hang, hang).URL)
		if err == nil {
			t.Error("discovery succeeded against a hanging server")
		}
		return err
	})

	p := newTestProvider(t, fakeGoogle(t, nil, hang))
	if err := within(t, "code exchange", func() error { return exchangeErr(p) }); !errors.Is(err, application.ErrIdentityUnavailable) {
		t.Errorf("Exchange() = %v, want ErrIdentityUnavailable", err)
	}
	if err := within(t, "token refresh", func() error { return p.Verify(context.Background(), "rt") }); !errors.Is(err, application.ErrIdentityUnavailable) {
		t.Errorf("Verify() = %v, want ErrIdentityUnavailable", err)
	}
}
