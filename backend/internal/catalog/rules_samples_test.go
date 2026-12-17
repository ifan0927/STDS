package catalog_test

import (
	"strings"
	"testing"
)

// Violation samples: each is a small package that breaks one rule of
// rules_test.go, type-checked as if it sat at the given import path. They
// keep the rules honest: a rule that stops reporting fails here, not
// months later in a review.

const (
	sampleApplication = modulePath + "/internal/sample/application"
	sampleAPI         = modulePath + "/internal/sample/api"
)

// applicationHeader starts every application sample with a port, a
// service, and a legitimate use case.
const applicationHeader = `package application

import (
	"context"

	"stds/backend/internal/platform/application/usecase"
)

type Store interface {
	Delete(ctx context.Context, id string) error
}

type Service struct {
	View usecase.UseCase[string, string]
}

var _ = context.Background
`

var ruleSamples = []struct {
	name string
	path string
	src  string
	want []string // each must be part of some finding; none means the sample is clean
}{
	// What an application package may look like.
	{
		name: "clean application package",
		path: sampleApplication,
		src: `package application

import (
	"context"
	"errors"

	"stds/backend/internal/platform/application/usecase"
)

const Limit = 10

var ErrGone = errors.New("gone")

type Store interface {
	Delete(ctx context.Context, id string) error
}

type Config struct {
	Names []string
	Until map[string]int
}

type Outcome struct {
	Actor usecase.Actor
	Cause error
	Notes *Config
}

type Service struct {
	View usecase.UseCase[string, string]
}

type Auth struct {
	Begin usecase.Exempt[string, Outcome]
	inner usecase.Exempt[string, string]
	store Store
}

func NewService(deps *usecase.Deps, cfg Config, store Store) *Service {
	return &Service{View: usecase.New(deps, usecase.ActionProfileView, usecase.NoAudit[string, string](),
		func(ctx context.Context, _ usecase.Call, id string) (string, error) { return id, store.Delete(ctx, id) })}
}
`,
	},

	// Constructors that are really operations.
	{
		name: "constructor returns an error",
		path: sampleApplication,
		src:  applicationHeader + `func NewPurge(s Store, id string) error { return nil }`,
		want: []string{"constructor NewPurge must return exactly one value"},
	},
	{
		name: "constructor returns a service and an error",
		path: sampleApplication,
		src:  applicationHeader + `func NewService(s Store) (*Service, error) { return nil, nil }`,
		want: []string{"constructor NewService must return exactly one value"},
	},
	{
		name: "constructor returns an interface",
		path: sampleApplication,
		src:  applicationHeader + `func NewStore() Store { return nil }`,
		want: []string{"constructor NewStore must return exactly one value"},
	},
	{
		name: "constructor returns a function",
		path: sampleApplication,
		src:  applicationHeader + `func NewPurge(s Store) func(context.Context) error { return nil }`,
		want: []string{"constructor NewPurge must return exactly one value"},
	},
	{
		name: "constructor returns another package's struct",
		path: sampleApplication,
		src:  applicationHeader + `func NewActor() *usecase.Actor { return nil }`,
		want: []string{"constructor NewActor must return exactly one value"},
	},
	{
		name: "constructor takes a context",
		path: sampleApplication,
		src:  applicationHeader + `func NewService(ctx context.Context, s Store) *Service { return &Service{} }`,
		want: []string{"constructor NewService takes a context.Context"},
	},
	{
		name: "constructor writes through a port while building",
		path: sampleApplication,
		src: applicationHeader + `func NewService(s Store) *Service {
	_ = s.Delete(context.Background(), "all")
	return &Service{}
}`,
		want: []string{"constructor NewService calls Delete on an interface while building"},
	},

	// Other exported things that can run code.
	{
		name: "exported function",
		path: sampleApplication,
		src:  applicationHeader + `func Purge(ctx context.Context, s Store) error { return s.Delete(ctx, "all") }`,
		want: []string{"exported function Purge"},
	},
	{
		name: "exported method",
		path: sampleApplication,
		src:  applicationHeader + `func (s *Service) Purge(ctx context.Context) error { return nil }`,
		want: []string{"exported method Service.Purge"},
	},
	{
		name: "exported method on an unexported type",
		path: sampleApplication,
		src: applicationHeader + `type flows struct{}

func (flows) Purge(ctx context.Context) error { return nil }`,
		want: []string{"exported method flows.Purge"},
	},
	{
		name: "function field",
		path: sampleApplication,
		src:  applicationHeader + `type Ops struct{ Purge func(ctx context.Context) error }`,
		want: []string{"exported field Ops.Purge holds a function"},
	},
	{
		name: "field of a named function type",
		path: sampleApplication,
		src: applicationHeader + `type Op func(ctx context.Context) error

type Ops struct{ Purge Op }`,
		want: []string{"exported field Ops.Purge holds a function"},
	},
	{
		name: "function field on an unexported struct",
		path: sampleApplication,
		src:  applicationHeader + `type ops struct{ Purge func(ctx context.Context) error }`,
		want: []string{"exported field ops.Purge holds a function"},
	},
	{
		name: "function inside a map of slices",
		path: sampleApplication,
		src:  applicationHeader + `type Ops struct{ ByName map[string][]func() error }`,
		want: []string{"exported field Ops.ByName holds a function"},
	},
	{
		name: "function behind a pointer to a nested struct",
		path: sampleApplication,
		src:  applicationHeader + `type Ops struct{ Inner *struct{ Run func() error } }`,
		want: []string{"exported field Ops.Inner holds a function"},
	},
	{
		name: "exported function variable",
		path: sampleApplication,
		src:  applicationHeader + `var Purge = func(ctx context.Context, s Store) error { return s.Delete(ctx, "all") }`,
		want: []string{"exported variable Purge holds a function"},
	},
	{
		name: "exported variable of a port type",
		path: sampleApplication,
		src:  applicationHeader + `var Default Store`,
		want: []string{"exported variable Default holds an interface"},
	},
	{
		name: "port exposed through a field",
		path: sampleApplication,
		src:  applicationHeader + `type Ops struct{ Store Store }`,
		want: []string{"exported field Ops.Store holds an interface"},
	},
	{
		name: "any exposed through a field",
		path: sampleApplication,
		src:  applicationHeader + `type Ops struct{ Extra any }`,
		want: []string{"exported field Ops.Extra holds an interface"},
	},
	{
		name: "embedded port promotes its methods",
		path: sampleApplication,
		src:  applicationHeader + `type Ops struct{ Store }`,
		want: []string{"exported field Ops.Store holds an interface", "type Ops promotes method Delete"},
	},
	{
		name: "embedded unexported port promotes its methods",
		path: sampleApplication,
		src: applicationHeader + `type store interface {
	Delete(ctx context.Context, id string) error
}

type Ops struct{ store }`,
		want: []string{"type Ops promotes method Delete"},
	},
	{
		name: "type parameter exposed through a field",
		path: sampleApplication,
		src:  applicationHeader + `type Ops[T any] struct{ Run T }`,
		want: []string{"exported field Ops.Run holds a type parameter"},
	},

	// Transactions and audit entries belong to the framework.
	{
		name: "application takes the transaction runner",
		path: sampleApplication,
		src:  applicationHeader + `func NewService(tx usecase.TxRunner) *Service { return &Service{} }`,
		want: []string{"application code must not use usecase.TxRunner"},
	},
	{
		name: "application keeps the audit writer",
		path: sampleApplication,
		src:  applicationHeader + `type flows struct{ audit usecase.AuditWriter }`,
		want: []string{"application code must not use usecase.AuditWriter"},
	},
	{
		name: "application builds its own Deps",
		path: sampleApplication,
		src:  applicationHeader + `var deps = usecase.NewDeps(nil, nil, nil, nil)`,
		want: []string{"application code must not call usecase.NewDeps"},
	},

	// Which packages the rules apply to: the exact path decides, not a prefix.
	{
		name: "package whose name starts like the framework's",
		path: frameworkPath + "bypass",
		src:  applicationHeader + `func Purge() {}`,
		want: []string{"exported function Purge"},
	},
	{
		name: "package below the framework's directory",
		path: frameworkPath + "/extra",
		src:  applicationHeader + `func Purge() {}`,
		want: []string{"exported function Purge"},
	},
	{
		name: "another module's package named usecase",
		path: modulePath + "/internal/billing/application/usecase",
		src:  applicationHeader + `func Purge() {}`,
		want: []string{"exported function Purge"},
	},
	{
		name: "subpackage of an application package",
		path: sampleApplication + "/reports",
		src:  applicationHeader + `func Purge() {}`,
		want: []string{"exported function Purge"},
	},

	// Where operations may be built.
	{
		name: "exempt operation outside the platform module",
		path: modulePath + "/internal/billing/application",
		src: applicationHeader + `type Open struct{ Run usecase.Exempt[string, string] }

func NewOpen(deps *usecase.Deps) *Open {
	return &Open{Run: usecase.NewExempt(deps, usecase.ActionSessionEnd, usecase.NoAudit[string, string](),
		usecase.NoPrepare[string], func(_ context.Context, _ usecase.Call, in string) (string, error) { return in, nil })}
}`,
		want: []string{"usecase.NewExempt outside " + platformApp},
	},
	{
		name: "use case built in an api package",
		path: sampleAPI,
		src: `package api

import (
	"context"

	"stds/backend/internal/platform/application/usecase"
)

func build(deps *usecase.Deps) usecase.UseCase[string, string] {
	return usecase.New(deps, usecase.ActionProfileView, usecase.NoAudit[string, string](),
		func(_ context.Context, _ usecase.Call, in string) (string, error) { return in, nil })
}`,
		want: []string{"usecase.New outside an application package", "api code names usecase.Deps"},
	},

	// The api layer reaches the database only through operations.
	{
		name: "clean api package",
		path: sampleAPI,
		src: `package api

import (
	"context"
	"errors"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

type Auth struct{ App *application.Auth }

func (a *Auth) logout(ctx context.Context, token string) (usecase.Actor, error) {
	_, err := a.App.EndSession.Execute(ctx, token)
	if errors.Is(err, application.ErrConsentRequired) {
		return usecase.Actor{}, nil
	}
	var kind interface{ Kind() string }
	_ = errors.As(err, &kind)
	return usecase.Actor{UserID: "u"}, err
}`,
	},
	{
		name: "api holds and calls a store",
		path: sampleAPI,
		src: `package api

import (
	"context"
	"time"

	"stds/backend/internal/platform/application"
)

type Auth struct{ Store application.AuthStore }

func (a *Auth) logout(ctx context.Context, id string) error {
	return a.Store.RevokeSession(ctx, id, time.Now())
}`,
		want: []string{"api code names the port application.AuthStore", "api code calls the port method application.RevokeSession"},
	},
	{
		name: "api runs its own transaction and audit entry",
		path: sampleAPI,
		src: `package api

import (
	"context"

	"stds/backend/internal/platform/application/usecase"
)

type Auth struct {
	Tx    usecase.TxRunner
	Audit usecase.AuditWriter
}

func (a *Auth) grant(ctx context.Context) error {
	return a.Tx.InTx(ctx, func(ctx context.Context) error { return a.Audit.Write(ctx, usecase.AuditEntry{}) })
}`,
		want: []string{
			"api code names the port usecase.TxRunner", "api code calls the port method usecase.InTx",
			"api code names the port usecase.AuditWriter", "api code calls the port method usecase.Write",
		},
	},
	{
		name: "api builds Deps",
		path: sampleAPI,
		src: `package api

import "stds/backend/internal/platform/application/usecase"

var deps = usecase.NewDeps(nil, nil, nil, nil)`,
		want: []string{"api code calls usecase.NewDeps"},
	},

	// Domain purity (docs/adr/0013).
	{
		name: "clean domain package",
		path: modulePath + "/internal/sample/domain",
		src: `package domain

import (
	"errors"
	"strings"
	"time"
)

var ErrLate = errors.New("late")

func Due(start time.Time, days int) time.Time {
	d := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	return d.Add(time.Duration(days) * 24 * time.Hour).In(time.UTC)
}

func Late(due, now time.Time) bool { return now.Sub(due) > time.Hour && strings.TrimSpace("x") != "" }`,
	},
	{
		name: "domain reads the clock",
		path: modulePath + "/internal/sample/domain",
		src: `package domain

import "time"

func Age(t time.Time) time.Duration { return time.Since(t) + time.Until(t) }

func Today() time.Time { return time.Now() }`,
		want: []string{"domain uses time.Since", "domain uses time.Until", "domain uses time.Now"},
	},
	{
		name: "domain waits or reads the time zone",
		path: modulePath + "/internal/sample/domain",
		src: `package domain

import "time"

func Wait(t time.Time) time.Time {
	time.Sleep(time.Second)
	loc, _ := time.LoadLocation("Asia/Taipei")
	return t.Local().In(loc)
}`,
		want: []string{"domain uses time.Sleep", "domain uses time.LoadLocation", "domain calls time.Local"},
	},
	{
		name: "domain touches files and global state",
		path: modulePath + "/internal/sample/domain",
		src: `package domain

import (
	"math/rand"
	"os"
)

func Pick() int {
	_, _ = os.ReadFile("rules.txt")
	return rand.Int()
}`,
		want: []string{"domain imports math/rand", "domain imports os"},
	},

	// api code and domain (docs/adr/0001, 0013, 0014).
	{
		name: "clean api use of the error model",
		path: sampleAPI,
		src: `package api

import "stds/backend/internal/platform/domain"

func Status(err error) (string, bool) {
	errs := domain.AsErrors(err)
	if len(errs) == 0 {
		return domain.New(domain.ErrInternal).Code.ID(), false
	}
	var _ domain.Errors = domain.Errors{domain.AtField(domain.ErrInvalidRequest, "x")}
	return errs[0].Code.ID() + errs[0].Field, errs[0].Code.Kind() == domain.KindInvalid
}`,
	},
	{
		name: "api calls a domain business rule",
		path: sampleAPI,
		src: `package api

import "stds/backend/internal/platform/domain"

func Normalize(email string) string { return domain.NormalizeEmail(email) }`,
		want: []string{"api code uses domain.NormalizeEmail"},
	},
	{
		name: "api uses a domain constant and type",
		path: sampleAPI,
		src: `package api

import (
	"time"

	"stds/backend/internal/platform/domain"
)

func Expiry(now time.Time) time.Time { return domain.NewSessionTimes(now).ExpiresAt.Add(domain.SessionMaxAge) }`,
		want: []string{"api code uses domain.NewSessionTimes", "api code uses ExpiresAt of a domain type", "api code uses domain.SessionMaxAge"},
	},

	// Error codes (docs/adr/0007).
	{
		name: "clean domain package defining a code",
		path: modulePath + "/internal/sample/domain",
		src: `package domain

import pd "stds/backend/internal/platform/domain"

var ErrGone = pd.Define("sample.gone", pd.KindNotFound, "gone")`,
	},
	{
		name: "code defined inside a function",
		path: modulePath + "/internal/sample/domain",
		src: `package domain

import pd "stds/backend/internal/platform/domain"

func Lazy() pd.Code { return pd.Define("sample.lazy", pd.KindInvalid, "lazy") }`,
		want: []string{"domain.Define outside a package-level variable"},
	},
	{
		name: "code defined outside the domain layer",
		path: sampleApplication,
		src: `package application

import pd "stds/backend/internal/platform/domain"

var ErrApp = pd.Define("sample.app", pd.KindInvalid, "app")`,
		want: []string{"domain.Define outside a package-level variable"},
	},
	{
		name: "code literal",
		path: sampleApplication,
		src: `package application

import pd "stds/backend/internal/platform/domain"

var errZero = pd.New(pd.Code{})`,
		want: []string{"composite literal of domain.Code"},
	},
}

func TestRuleSamples(t *testing.T) {
	prog := load(t)
	for _, s := range ruleSamples {
		t.Run(s.name, func(t *testing.T) {
			p, err := prog.checkSource(s.path, s.src)
			if err != nil {
				t.Fatalf("the sample must compile: %v", err)
			}
			got := findings(p)
			if len(s.want) == 0 {
				if len(got) != 0 {
					t.Errorf("clean sample reported:\n%s", strings.Join(got, "\n"))
				}
				return
			}
			for _, want := range s.want {
				if !strings.Contains(strings.Join(got, "\n"), want) {
					t.Errorf("no finding contains %q; findings:\n%s", want, strings.Join(got, "\n"))
				}
			}
			if len(got) != len(s.want) {
				t.Errorf("got %d findings, want %d (each sample breaks only the rule it names):\n%s", len(got), len(s.want), strings.Join(got, "\n"))
			}
		})
	}
}

// The rules pick packages by their exact place in the module.
func TestLayerClassification(t *testing.T) {
	tests := []struct {
		path                   string
		framework, application bool
		layer                  string
	}{
		{frameworkPath, true, true, "application"},
		{frameworkPath + "bypass", false, true, "application"},
		{frameworkPath + "/extra", false, true, "application"},
		{platformApp, false, true, "application"},
		{modulePath + "/internal/billing/application/usecase", false, true, "application"},
		{modulePath + "/internal/platform/api", false, false, "api"},
		{modulePath + "/internal/platform/applicationx", false, false, "applicationx"},
		{modulePath + "/internal/platform/domain", false, false, "domain"},
		{modulePath + "/internal/server", false, false, ""},
		{modulePath + "/cmd/server", false, false, ""},
		{"example.com/other/internal/platform/application", false, false, ""},
	}
	for _, tt := range tests {
		if got := isFramework(tt.path); got != tt.framework {
			t.Errorf("isFramework(%q) = %v, want %v", tt.path, got, tt.framework)
		}
		if got := isApplicationLayer(tt.path); got != tt.application {
			t.Errorf("isApplicationLayer(%q) = %v, want %v", tt.path, got, tt.application)
		}
		if got := layerOf(tt.path); got != tt.layer {
			t.Errorf("layerOf(%q) = %q, want %q", tt.path, got, tt.layer)
		}
	}
}
