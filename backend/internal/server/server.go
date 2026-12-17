// Package server assembles the HTTP server from every module. It is the
// composition root: the only package that wires infrastructure into
// application and api.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	nethttpmw "github.com/oapi-codegen/nethttp-middleware"

	"stds/backend/internal/apigen"
	platformapi "stds/backend/internal/platform/api"
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// Config holds everything the server needs from main.
type Config struct {
	Logger      *slog.Logger
	Deps        *usecase.Deps
	Idempotency platformapp.IdempotencyStore
	// Ready reports whether dependencies (the database) are reachable.
	Ready func(ctx context.Context) error
	// Auth serves /auth/login, /auth/callback, and /auth/logout and
	// authenticates API requests. Tests may leave it nil and set
	// Authenticate instead.
	Auth         *platformapi.Auth
	Authenticate func(http.Handler) http.Handler
	// AppEnv is development, test, or production.
	AppEnv string
	// TestLogin enables POST /auth/test-login and accepts the sessions it
	// creates. New refuses it unless CheckTestLogin allows it.
	TestLogin bool
}

// CheckTestLogin refuses the test login double unless the binary was built
// with the testlogin tag and appEnv is development or test.
func CheckTestLogin(appEnv string, enabled bool) error {
	if !enabled {
		return nil
	}
	if !platformapi.TestLoginCompiled {
		return errors.New("AUTH_TEST_LOGIN is set but this binary was built without the testlogin tag")
	}
	if appEnv != "development" && appEnv != "test" {
		return fmt.Errorf("AUTH_TEST_LOGIN is not allowed when APP_ENV is %q", appEnv)
	}
	return nil
}

// handlers combines every module's handlers into apigen.StrictServerInterface.
type handlers struct {
	platformapi.Handlers
}

// New returns the root HTTP handler.
func New(cfg Config) (http.Handler, error) {
	if err := CheckTestLogin(cfg.AppEnv, cfg.TestLogin); err != nil {
		return nil, err
	}
	if cfg.Auth != nil {
		// Sessions from the test login double are accepted only when it is
		// enabled here, whatever the caller set.
		auth := *cfg.Auth
		auth.TestSessions = cfg.TestLogin
		cfg.Auth = &auth
	}
	spec, err := apigen.GetSwagger()
	if err != nil {
		return nil, err
	}

	strict := apigen.NewStrictHandlerWithOptions(
		handlers{Handlers: platformapi.Handlers{App: platformapp.NewService(cfg.Deps)}},
		nil,
		apigen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  invalidRequest,
			ResponseErrorHandlerFunc: platformapi.WriteProblem,
		},
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := cfg.Ready(ctx); err != nil {
			cfg.Logger.WarnContext(ctx, "not ready", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	authenticate := cfg.Authenticate
	if cfg.Auth != nil {
		mux.HandleFunc("GET /auth/login", cfg.Auth.Login)
		mux.HandleFunc("GET /auth/callback", cfg.Auth.Callback)
		mux.HandleFunc("POST /auth/logout", cfg.Auth.Logout)
		authenticate = cfg.Auth.Authenticate
	}
	if cfg.TestLogin {
		h := platformapi.TestLoginHandler(cfg.Auth)
		if h == nil || cfg.Auth == nil {
			return nil, errors.New("test login requested but not available in this build")
		}
		mux.Handle("POST /auth/test-login", h)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		platformapi.WriteProblem(w, r, domain.New(domain.ErrRouteNotFound))
	})

	// Generated middlewares wrap in list order, so the last one runs first.
	middlewares := []apigen.MiddlewareFunc{
		platformapi.Idempotency(cfg.Idempotency, cfg.Deps.Clock),
		validator(spec),
	}
	if authenticate != nil {
		middlewares = append(middlewares, authenticate)
	}
	apigen.HandlerWithOptions(strict, apigen.StdHTTPServerOptions{
		BaseURL:          "/api/v1",
		BaseRouter:       mux,
		Middlewares:      middlewares,
		ErrorHandlerFunc: invalidRequest,
	})

	return platformapi.AccessLog(cfg.Logger, mux), nil
}

// validator checks requests against the contract before handlers run.
func validator(spec *openapi3.T) apigen.MiddlewareFunc {
	return nethttpmw.OapiRequestValidatorWithOptions(spec, &nethttpmw.Options{
		SilenceServersWarning: true,
		Options: openapi3filter.Options{
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, _ nethttpmw.ErrorHandlerOpts) {
			invalidRequest(w, r, err)
		},
	})
}

// invalidRequest reports a request that does not match the contract,
// pointing at the offending field when the validator names one.
func invalidRequest(w http.ResponseWriter, r *http.Request, err error) {
	var schemaErr *openapi3.SchemaError
	if errors.As(err, &schemaErr) {
		if field := strings.Join(schemaErr.JSONPointer(), "."); field != "" {
			platformapi.WriteProblem(w, r, domain.AtField(domain.ErrInvalidRequest, field))
			return
		}
	}
	platformapi.WriteProblem(w, r, domain.New(domain.ErrInvalidRequest))
}
