package catalog_test

import (
	"fmt"
	"go/build/constraint"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The lint configuration and the source checks must agree, and every Go
// file must be linted by some golangci-lint run of make check.

// TestDomainAllowlistMatchesLint keeps depguard's domain-pure list in
// .golangci.yml and domainStdlib in rules_test.go the same.
func TestDomainAllowlistMatchesLint(t *testing.T) {
	cfg, err := os.ReadFile(filepath.Join("..", "..", ".golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	stdlib, domains := depguardAllowList(string(cfg), "domain-pure")
	want := slices.Sorted(maps.Keys(domainStdlib))
	if !slices.Equal(stdlib, want) {
		t.Errorf("depguard domain-pure admits %v; domainStdlib admits %v", stdlib, want)
	}
	for module := range upstream {
		if !slices.Contains(domains, modulePath+"/internal/"+module+"/domain") {
			t.Errorf("depguard domain-pure does not admit the %s domain", module)
		}
	}
}

// depguardAllowList returns the exact ("$"-terminated) entries of a rule's
// allow list, split into standard library and module packages.
func depguardAllowList(cfg, rule string) (stdlib, module []string) {
	var inRule, inAllow bool
	entry := regexp.MustCompile(`^\s+- "([^"]+)"\s*$`)
	for _, line := range strings.Split(cfg, "\n") {
		switch {
		case strings.TrimSpace(line) == rule+":":
			inRule = true
		case inRule && strings.TrimSpace(line) == "allow:":
			inAllow = true
		case inAllow && entry.MatchString(line):
			pkg := entry.FindStringSubmatch(line)[1]
			if exact, ok := strings.CutSuffix(pkg, "$"); ok {
				if strings.HasPrefix(exact, modulePath+"/") {
					module = append(module, exact)
				} else {
					stdlib = append(stdlib, exact)
				}
			} else {
				stdlib = append(stdlib, pkg+" (prefix match: add $)")
			}
		case inAllow:
			slices.Sort(stdlib)
			return stdlib, module
		}
	}
	slices.Sort(stdlib)
	return stdlib, module
}

// lintTagSets returns the build tags of each golangci-lint run in make
// check; an empty set is the run without tags.
func lintTagSets(t *testing.T) [][]string {
	t.Helper()
	makefile, err := os.ReadFile(filepath.Join("..", "..", "..", "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	run := regexp.MustCompile(`golangci-lint run(?: --build-tags[ =](\S+))? `)
	var sets [][]string
	for _, m := range run.FindAllStringSubmatch(string(makefile), -1) {
		var tags []string
		if m[1] != "" {
			tags = strings.Split(m[1], ",")
		}
		sets = append(sets, tags)
	}
	return sets
}

// toolchainTags are satisfied on the machines that run make check.
func toolchainTag(tag string) bool {
	return strings.HasPrefix(tag, "go1.") || slices.Contains([]string{"gc", "unix", "linux", "darwin", "amd64", "arm64"}, tag)
}

// unlinted returns why a file with build constraint expr is linted by no
// run, or "" when some run sees it.
func unlinted(expr constraint.Expr, sets [][]string) string {
	if expr == nil {
		return ""
	}
	for _, set := range sets {
		if expr.Eval(func(tag string) bool { return slices.Contains(set, tag) || toolchainTag(tag) }) {
			return ""
		}
	}
	return fmt.Sprintf("build constraint %q excludes it from every golangci-lint run in make check %v", expr, sets)
}

func TestEveryGoFileIsLinted(t *testing.T) {
	sets := lintTagSets(t)
	if len(sets) < 2 {
		t.Fatalf("make check runs golangci-lint with tag sets %v; want the default run and one with the integration and testlogin tags", sets)
	}
	files := 0
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) && path != filepath.Join("..", "..") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		files++
		expr, err := buildConstraint(path)
		if err != nil {
			return err
		}
		if why := unlinted(expr, sets); why != "" {
			t.Errorf("%s: %s", path, why)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("found no Go files; the check is not looking at the code")
	}
}

// buildConstraint returns the //go:build expression of a file, or nil.
func buildConstraint(path string) (constraint.Expr, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSpace(line)
		if constraint.IsGoBuild(line) {
			return constraint.Parse(line)
		}
		if line != "" && !strings.HasPrefix(line, "//") {
			return nil, nil // constraints come before the package clause
		}
	}
	return nil, nil
}

func TestUnlintedSamples(t *testing.T) {
	sets := [][]string{nil, {"integration", "testlogin"}}
	for src, want := range map[string]bool{
		"":                                     false,
		"//go:build testlogin":                 false,
		"//go:build !testlogin":                false,
		"//go:build integration":               false,
		"//go:build integration && testlogin":  false,
		"//go:build integration && !testlogin": true,
		"//go:build e2e":                       true,
		"//go:build windows":                   true,
	} {
		var expr constraint.Expr
		if src != "" {
			var err error
			if expr, err = constraint.Parse(src); err != nil {
				t.Fatal(err)
			}
		}
		if got := unlinted(expr, sets) != ""; got != want {
			t.Errorf("%q: unlinted = %v, want %v", src, got, want)
		}
	}
}
