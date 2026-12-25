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
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	nethttpmw "github.com/oapi-codegen/nethttp-middleware"

	"stds/backend/internal/apigen"
	leasingapi "stds/backend/internal/leasing/api"
	leasingapp "stds/backend/internal/leasing/application"
	platformapi "stds/backend/internal/platform/api"
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// Config holds everything the server needs from main.
type Config struct {
	Logger *slog.Logger
	Deps   *usecase.Deps
	// AllowedDomains are the Google Workspace domains allowed to log in.
	// People can be created only with an email in one of them.
	AllowedDomains []string
	// Users stores the people administrators manage.
	Users      platformapp.UserStore
	Facilities leasingapp.FacilityStore
	Parties    leasingapp.PartyStore
	Properties leasingapp.PropertyStore
	Rooms      leasingapp.RoomStore
	// Ready reports whether dependencies (the database) are reachable.
	Ready func(ctx context.Context) error
	// Login serves /auth/login, /auth/callback, and /auth/logout and
	// authenticates API requests. Tests may leave it nil and set
	// Authenticate instead.
	Login        *LoginConfig
	Authenticate func(http.Handler) http.Handler
	// AppEnv is development, test, or production.
	AppEnv string
	// TestLogin enables POST /auth/test-login and accepts the sessions it
	// creates. New refuses it unless CheckTestLogin allows it.
	TestLogin bool
	// StaticDir is the built frontend. When set, GET and HEAD requests
	// outside /api/, /auth/, /healthz, and /readyz get its files, and
	// addresses that are not files get its index.html (the frontend's own
	// routing). Empty serves no files.
	StaticDir string
}

// LoginConfig is the login configuration and the services login needs.
type LoginConfig struct {
	BaseURL         string   // public URL of the frontend, e.g. http://localhost:4200
	BootstrapAdmins []string // emails eligible to become the first admin
	// Provider is Google. Nil runs the server without Google login, which
	// New allows only together with TestLogin (end-to-end tests).
	Provider platformapp.IdentityProvider
	Store    platformapp.AuthStore
}

// CheckTestLogin refuses the test login double unless the binary was built
// with the testlogin tag and appEnv is development or test.
func CheckTestLogin(appEnv string, enabled bool) error {
	if !enabled {
		return nil
	}
	if !platformapp.TestLoginCompiled {
		return errors.New("AUTH_TEST_LOGIN is set but this binary was built without the testlogin tag")
	}
	if appEnv != "development" && appEnv != "test" {
		return fmt.Errorf("AUTH_TEST_LOGIN is not allowed when APP_ENV is %q", appEnv)
	}
	return nil
}

// apiBase is where the generated API routes are mounted.
const apiBase = "/api/v1"

// handlers combines every module's handlers into apigen.StrictServerInterface.
type handlers struct {
	platformapi.Handlers
	leasingapi.LeasingHandlers
}

// New returns the root HTTP handler.
func New(cfg Config) (http.Handler, error) {
	if err := CheckTestLogin(cfg.AppEnv, cfg.TestLogin); err != nil {
		return nil, err
	}
	if cfg.Users == nil {
		return nil, errors.New("server: no user store configured")
	}
	if cfg.Facilities == nil {
		return nil, errors.New("server: no facility store configured")
	}
	if cfg.Parties == nil {
		return nil, errors.New("server: no party store configured")
	}
	if cfg.Properties == nil {
		return nil, errors.New("server: no property store configured")
	}
	if cfg.Rooms == nil {
		return nil, errors.New("server: no room store configured")
	}
	var auth *platformapi.Auth
	if l := cfg.Login; l != nil {
		provider := l.Provider
		if provider == nil {
			if !cfg.TestLogin {
				return nil, errors.New("server: login needs an identity provider unless the test login double is enabled")
			}
			provider = noProvider{}
		}
		auth = &platformapi.Auth{
			// Sessions from the test login double are accepted only when it
			// is enabled here.
			App: platformapp.NewAuth(cfg.Deps, platformapp.AuthConfig{
				AllowedDomains: cfg.AllowedDomains, BootstrapAdmins: l.BootstrapAdmins, TestSessions: cfg.TestLogin,
			}, provider, l.Store),
			BaseURL: l.BaseURL,
			Logger:  cfg.Logger,
		}
	}
	spec, err := apigen.GetSwagger()
	if err != nil {
		return nil, err
	}

	strict := apigen.NewStrictHandlerWithOptions(
		handlers{
			Handlers:        platformapi.Handlers{App: platformapp.NewService(cfg.Deps, cfg.AllowedDomains, cfg.Users)},
			LeasingHandlers: leasingapi.LeasingHandlers{App: leasingapp.NewService(cfg.Deps, cfg.Facilities, cfg.Parties, cfg.Properties, cfg.Rooms)},
		},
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
	if auth != nil {
		if cfg.Login.Provider != nil {
			mux.HandleFunc("GET /auth/login", auth.Login)
			mux.HandleFunc("GET /auth/callback", auth.Callback)
		}
		mux.HandleFunc("POST /auth/logout", auth.Logout)
		authenticate = auth.Authenticate
	}
	if cfg.TestLogin {
		if auth == nil {
			return nil, errors.New("test login requested without a login configuration")
		}
		h := platformapi.TestLoginHandler(auth)
		if h == nil {
			return nil, errors.New("test login requested but not available in this build")
		}
		mux.Handle("POST /auth/test-login", h)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		platformapi.WriteProblem(w, r, domain.New(domain.ErrRouteNotFound))
	})
	if cfg.StaticDir != "" {
		files, err := staticFiles(cfg.StaticDir)
		if err != nil {
			return nil, err
		}
		mux.Handle("/", files)
	}

	// Generated middlewares wrap in list order, so the last one runs first.
	middlewares := []apigen.MiddlewareFunc{validator(spec)}
	if authenticate != nil {
		middlewares = append(middlewares, authenticate)
	}
	apigen.HandlerWithOptions(strict, apigen.StdHTTPServerOptions{
		BaseURL:          apiBase,
		BaseRouter:       mux,
		Middlewares:      middlewares,
		ErrorHandlerFunc: invalidRequest,
	})

	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		return nil, err
	}
	return platformapi.AccessLog(cfg.Logger, apiQuery(router, mux)), nil
}

// apiQuery prepares the query string of API requests. It wraps the router
// because the generated handler binds query parameters before any generated
// middleware runs. Go reads an unencoded ";" as an error and drops the
// whole pair, so it is escaped here and becomes ordinary text, the same as
// %3B. A parameter the operation declares that would be read as absent,
// because its value cannot be decoded or the query has too many pairs, is
// refused. Undeclared parameters stay
// ignored, and requests the contract has no operation for go on to the
// router.
func apiQuery(router routers.Router, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiBase && !strings.HasPrefix(r.URL.Path, apiBase+"/") {
			next.ServeHTTP(w, r)
			return
		}
		query := strings.ReplaceAll(r.URL.RawQuery, ";", "%3B")
		if route, _, err := router.FindRoute(r); err == nil && misreadParam(route, query) {
			platformapi.WriteProblem(w, r, domain.New(domain.ErrInvalidRequest))
			return
		}
		if query == r.URL.RawQuery {
			next.ServeHTTP(w, r)
			return
		}
		u := *r.URL
		u.RawQuery = query
		escaped := r.WithContext(r.Context())
		escaped.URL = &u
		next.ServeHTTP(w, escaped)
		// AccessLog reads the matched route from the request it passed down.
		r.Pattern = escaped.Pattern
	})
}

// misreadParam reports whether the generated handler would misread a query
// parameter the route declares: its value cannot be decoded, or Go's parser
// drops it although it decodes, as it drops every pair of a query with more
// pairs than its limit. It splits pairs the way url.ParseQuery does. A key
// that cannot be decoded is no declared name, so that pair is ignored like
// any undeclared parameter.
func misreadParam(route *routers.Route, query string) bool {
	var declared []string
	for rest := query; rest != ""; {
		var pair string
		pair, rest, _ = strings.Cut(rest, "&")
		rawKey, rawValue, _ := strings.Cut(pair, "=")
		key, err := url.QueryUnescape(rawKey)
		if err != nil || !declaresQuery(route, key) {
			continue
		}
		if _, err := url.QueryUnescape(rawValue); err != nil {
			return true
		}
		declared = append(declared, key)
	}
	if len(declared) == 0 {
		return false
	}
	values, _ := url.ParseQuery(query)
	for _, key := range declared {
		if !values.Has(key) {
			return true
		}
	}
	return false
}

func declaresQuery(route *routers.Route, name string) bool {
	for _, params := range []openapi3.Parameters{route.PathItem.Parameters, route.Operation.Parameters} {
		for _, p := range params {
			if p.Value != nil && p.Value.In == openapi3.ParameterInQuery && p.Value.Name == name {
				return true
			}
		}
	}
	return false
}

// noProvider stands in for Google when the server runs with only the test
// login double. The Google login routes are not served then, so it is only
// asked to confirm accounts of Google sessions already in the database; it
// cannot, and such a session ends after the usual grace period.
type noProvider struct{}

var errNoProvider = errors.New("google login is not configured")

func (noProvider) AuthURL(string, string, string, bool) string { return "" }

func (noProvider) Exchange(context.Context, string, string, string) (platformapp.LoginResult, error) {
	return platformapp.LoginResult{}, errNoProvider
}

func (noProvider) Verify(context.Context, string) error {
	return fmt.Errorf("%w: %w", platformapp.ErrIdentityUnavailable, errNoProvider)
}

// validator checks requests against the contract before handlers run.
func validator(spec *openapi3.T) apigen.MiddlewareFunc {
	return nethttpmw.OapiRequestValidatorWithOptions(spec, &nethttpmw.Options{
		SilenceServersWarning: true,
		Options: openapi3filter.Options{
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
			MultiError:         true,
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, _ nethttpmw.ErrorHandlerOpts) {
			invalidRequest(w, r, err)
		},
	})
}

// kin-openapi groups request errors by parameter and body. The body
// can itself contain multiple schema errors, including several per field.
func invalidRequest(w http.ResponseWriter, r *http.Request, err error) {
	var errs domain.Errors
	seen := make(map[string]bool)
	var collect func(error)
	collect = func(err error) {
		var field string
		switch e := err.(type) {
		case openapi3.MultiError:
			for _, failure := range e {
				collect(failure)
			}
			return
		case *openapi3filter.RequestError:
			if e.Parameter == nil {
				collect(e.Err)
				return
			}
			field = e.Parameter.Name
		case *openapi3.SchemaError:
			field = requestFieldPath(e.JSONPointer())
		default:
			field = generatedParamName(err)
		}
		if !seen[field] {
			seen[field] = true
			errs = append(errs, domain.AtField(domain.ErrInvalidRequest, field))
		}
	}
	collect(err)
	platformapi.WriteProblem(w, r, errs)
}

// An empty pointer denotes a request-level error. Array indices use the
// same notation as domain errors, e.g. items[0].amount.
func requestFieldPath(path []string) string {
	var field strings.Builder
	for _, part := range path {
		if _, err := strconv.ParseUint(part, 10, 64); err == nil {
			field.WriteString("[" + part + "]")
			continue
		}
		if field.Len() > 0 {
			field.WriteByte('.')
		}
		field.WriteString(part)
	}
	return field.String()
}

// generatedParamName returns the parameter named by an error of the
// generated handler, or "". The handler binds parameters (a page that is
// not a number, an ID that is not a UUID, a missing header) before the
// validator middleware runs, so these errors never reach the validator.
// errors.As also finds them when they arrive wrapped.
func generatedParamName(err error) string {
	var (
		format   *apigen.InvalidParamFormatError
		required *apigen.RequiredParamError
		header   *apigen.RequiredHeaderError
		tooMany  *apigen.TooManyValuesForParamError
		unmarsh  *apigen.UnmarshalingParamError
		cookie   *apigen.UnescapedCookieParamError
	)
	switch {
	case errors.As(err, &format):
		return format.ParamName
	case errors.As(err, &required):
		return required.ParamName
	case errors.As(err, &header):
		return header.ParamName
	case errors.As(err, &tooMany):
		return tooMany.ParamName
	case errors.As(err, &unmarsh):
		return unmarsh.ParamName
	case errors.As(err, &cookie):
		return cookie.ParamName
	}
	return ""
}
