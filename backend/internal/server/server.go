// Package server assembles the HTTP server from every module. It is the
// composition root: the only package that wires infrastructure into
// application and api.
package server

import (
	"context"
	"errors"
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
	// Authenticate puts the actor into the request context. Until login
	// exists it is nil and every API call is unauthenticated.
	Authenticate func(http.Handler) http.Handler
}

// handlers combines every module's handlers into apigen.StrictServerInterface.
type handlers struct {
	platformapi.Handlers
}

// New returns the root HTTP handler.
func New(cfg Config) (http.Handler, error) {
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
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		platformapi.WriteProblem(w, r, domain.New(domain.ErrRouteNotFound))
	})

	// Generated middlewares wrap in list order, so the last one runs first.
	middlewares := []apigen.MiddlewareFunc{
		platformapi.Idempotency(cfg.Idempotency, cfg.Deps.Clock),
		validator(spec),
	}
	if cfg.Authenticate != nil {
		middlewares = append(middlewares, cfg.Authenticate)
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
