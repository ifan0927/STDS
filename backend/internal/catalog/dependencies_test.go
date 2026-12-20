package catalog_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Package classification and dependency rules (docs/adr/0013). Every
// package of the module must belong to a known category, and what it may
// depend on is checked on its full dependency list (go list -deps), so a
// forbidden dependency is caught even when it is reached through another
// package. depguard in .golangci.yml checks direct imports only.

// category is what a package is for.
type category string

const (
	catDomain         category = "domain"
	catApplication    category = "application"
	catAPI            category = "api"
	catInfrastructure category = "infrastructure"
	catContract       category = "contract"    // internal/apigen: code generated from the OpenAPI contract
	catCatalog        category = "catalog"     // internal/catalog: links modules for checks and documents
	catComposition    category = "composition" // internal/server and cmd/*: wires everything together
)

// upstream lists, for each module, the modules it may depend on (itself
// included), per docs/adr/0001.
var upstream = map[string][]string{
	"platform":  {"platform"},
	"billing":   {"billing", "platform"},
	"leasing":   {"leasing", "billing", "platform"},
	"scrivener": {"scrivener", "billing", "platform"},
}

// classify returns the category and module of a module package, or ""
// when the package fits no category.
func classify(importPath string) (category, string) {
	rest, ok := strings.CutPrefix(importPath, modulePath+"/")
	if !ok {
		return "", ""
	}
	parts := strings.Split(rest, "/")
	switch {
	case rest == "internal/apigen":
		return catContract, ""
	case rest == "internal/catalog":
		return catCatalog, ""
	case rest == "internal/server", len(parts) == 2 && parts[0] == "cmd":
		return catComposition, ""
	case len(parts) >= 3 && parts[0] == "internal" && upstream[parts[1]] != nil:
		switch c := category(parts[2]); c {
		case catDomain, catApplication, catAPI, catInfrastructure:
			return c, parts[1]
		case catContract, catCatalog, catComposition:
			return "", ""
		}
	}
	return "", ""
}

// mayDependOn lists, per category, the categories it may depend on within
// the module; the dependency's module must also be upstream of the
// package's own. Composition may depend on everything but the catalog.
var mayDependOn = map[category][]category{
	catDomain:         {catDomain},
	catApplication:    {catDomain, catApplication},
	catAPI:            {catDomain, catApplication, catAPI, catContract},
	catInfrastructure: {catDomain, catApplication, catInfrastructure},
	catContract:       {},
	catCatalog:        {catDomain, catApplication},
	catComposition:    {catDomain, catApplication, catAPI, catInfrastructure, catContract, catComposition},
}

// isDatabasePackage reports a package that talks to a database; only
// infrastructure and composition may reach one. database/sql/driver is not
// one: it holds only interfaces, and generated contract types implement them.
func isDatabasePackage(path string) bool {
	return path == "database/sql" || path == "github.com/jackc/pgx" || strings.HasPrefix(path, "github.com/jackc/pgx/")
}

// dependencyFindings checks one package against its full dependency list.
func dependencyFindings(importPath string, deps []string) []string {
	cat, mod := classify(importPath)
	if cat == "" {
		return []string{fmt.Sprintf("%s is not classified: put it under internal/<module>/{domain,application,api,infrastructure}, or add a category in internal/catalog with an ADR", importPath)}
	}
	var out []string
	for _, dep := range deps {
		if isDatabasePackage(dep) && cat != catInfrastructure && cat != catComposition {
			out = append(out, fmt.Sprintf("%s (%s) depends on %s: only infrastructure reaches the database", importPath, cat, dep))
		}
		if !strings.HasPrefix(dep, modulePath+"/") {
			continue
		}
		depCat, depMod := classify(dep)
		switch {
		case depCat == "":
			out = append(out, fmt.Sprintf("%s depends on %s, which is not classified", importPath, dep))
		case !slices.Contains(mayDependOn[cat], depCat):
			out = append(out, fmt.Sprintf("%s (%s) depends on %s (%s), directly or through another package", importPath, cat, dep, depCat))
		case mod != "" && depMod != "" && !slices.Contains(upstream[mod], depMod):
			out = append(out, fmt.Sprintf("%s (module %s) depends on %s (module %s), against the module direction", importPath, mod, dep, depMod))
		}
	}
	return out
}

func TestEveryPackageIsClassifiedAndDependsOnlyDownward(t *testing.T) {
	prog := load(t)
	seen := make(map[category]bool)
	for _, p := range prog.packages {
		cat, _ := classify(p.ImportPath)
		seen[cat] = true
		for _, f := range dependencyFindings(p.ImportPath, p.Deps) {
			t.Error(f)
		}
	}
	for _, c := range []category{catDomain, catApplication, catAPI, catInfrastructure, catComposition} {
		if !seen[c] {
			t.Errorf("no %s package found; the check is not looking at the code", c)
		}
	}
}

const (
	sPlatformApp = modulePath + "/internal/platform/application"
	sPlatformAPI = modulePath + "/internal/platform/api"
)

// Violation and clean samples for dependencyFindings.
func TestDependencySamples(t *testing.T) {
	tests := []struct {
		name string
		path string
		deps []string
		want []string // each must be part of some finding; none means clean
	}{
		{"clean api", sPlatformAPI, []string{"net/http", sPlatformApp, modulePath + "/internal/platform/domain", modulePath + "/internal/apigen", "github.com/getkin/kin-openapi/openapi3"}, nil},
		{"clean billing infrastructure", modulePath + "/internal/billing/infrastructure/postgres",
			[]string{modulePath + "/internal/platform/infrastructure/postgres", modulePath + "/internal/billing/application", "github.com/jackc/pgx/v5"}, nil},
		{"clean composition", modulePath + "/cmd/server", []string{modulePath + "/internal/server", modulePath + "/internal/platform/infrastructure/postgres", "github.com/jackc/pgx/v5"}, nil},
		{"unclassified package", modulePath + "/internal/shared", nil, []string{"internal/shared is not classified"}},
		{"unknown layer", modulePath + "/internal/platform/util", nil, []string{"internal/platform/util is not classified"}},
		{"unknown module", modulePath + "/internal/sales/domain", nil, []string{"internal/sales/domain is not classified"}},
		{"module root", modulePath + "/internal/platform", nil, []string{"internal/platform is not classified"}},
		{"dependency on an unclassified package", sPlatformApp, []string{modulePath + "/internal/shared"}, []string{"which is not classified"}},
		{"application on the contract", sPlatformApp, []string{modulePath + "/internal/apigen"}, []string{"depends on stds/backend/internal/apigen (contract)"}},
		{"application on infrastructure, indirectly", sPlatformApp,
			[]string{modulePath + "/internal/platform/application/usecase", modulePath + "/internal/platform/infrastructure/postgres"},
			[]string{"depends on stds/backend/internal/platform/infrastructure/postgres (infrastructure), directly or through"}},
		{"api reaches the database through a helper", sPlatformAPI, []string{"github.com/jackc/pgx/v5/pgxpool"}, []string{"only infrastructure reaches the database"}},
		{"application on database/sql", sPlatformApp, []string{"database/sql", "database/sql/driver"}, []string{"depends on database/sql:"}},
		{"domain on application", modulePath + "/internal/platform/domain", []string{sPlatformApp}, []string{"(domain) depends on"}},
		{"billing on leasing", modulePath + "/internal/billing/domain", []string{modulePath + "/internal/leasing/domain"}, []string{"against the module direction"}},
		{"infrastructure on api", modulePath + "/internal/platform/infrastructure/google", []string{sPlatformAPI}, []string{"(infrastructure) depends on stds/backend/internal/platform/api (api)"}},
		{"contract on the platform", modulePath + "/internal/apigen", []string{modulePath + "/internal/platform/domain"}, []string{"(contract) depends on"}},
		{"catalog on the server", modulePath + "/internal/catalog", []string{modulePath + "/internal/server"}, []string{"(catalog) depends on stds/backend/internal/server (composition)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dependencyFindings(tt.path, tt.deps)
			joined := strings.Join(got, "\n")
			if len(tt.want) == 0 && len(got) != 0 {
				t.Errorf("clean sample reported:\n%s", joined)
			}
			for _, w := range tt.want {
				if !strings.Contains(joined, w) {
					t.Errorf("no finding contains %q; findings:\n%s", w, joined)
				}
			}
			if len(tt.want) > 0 && len(got) != len(tt.want) {
				t.Errorf("got %d findings, want %d:\n%s", len(got), len(tt.want), joined)
			}
		})
	}
}
