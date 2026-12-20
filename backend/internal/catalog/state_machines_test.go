package catalog_test

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// A sample cannot detect filters aimed at other packages, types or constants.
func TestExhaustiveConfig(t *testing.T) {
	data, err := os.ReadFile("../../.golangci.yml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Linters struct {
			Enable, Disable []string
			Settings        struct {
				Exhaustive struct {
					Check   []string
					Options map[string]any `yaml:",inline"`
				}
			}
			Exclusions struct {
				Rules          []struct{ Linters []string }
				Generated      string
				Paths, Presets []string
				Except         []string `yaml:"paths-except"`
			}
		}
		Run    map[string]any
		Issues map[string]any
	}
	if err := yaml.Load(data, &cfg); err != nil {
		t.Fatal(err)
	}
	l := cfg.Linters
	if !slices.Contains(l.Enable, "exhaustive") || slices.Contains(l.Disable, "exhaustive") {
		t.Error("enable exhaustive in .golangci.yml")
	}
	e := l.Settings.Exhaustive
	if !slices.Contains(e.Check, "switch") || !slices.Contains(e.Check, "mapliteral") {
		t.Errorf("exhaustive.check = %v, want switch and mapliteral", e.Check)
	}
	// v2.16.0 also honors deprecated ignore and explicit-exhaustive options.
	for k, v := range e.Options {
		if k != "default-case-required" && k != "case-nil-required" && v != false {
			t.Errorf("exhaustive.%s = %v may narrow coverage", k, v)
		}
	}
	x := l.Exclusions
	if len(x.Paths)+len(x.Except)+len(x.Presets) != 0 || x.Generated == "lax" {
		t.Errorf("global exclusions may hide exhaustive: %+v", x)
	}
	for _, rule := range x.Rules {
		if len(rule.Linters) == 0 || slices.Contains(rule.Linters, "exhaustive") {
			t.Errorf("exclusion applies to exhaustive: %+v", rule)
		}
	}
	if cfg.Run["tests"] == false || cfg.Run["build-tags"] != nil || cfg.Run["issues-exit-code"] == 0 {
		t.Errorf("run settings may bypass exhaustive: %v", cfg.Run)
	}
	for k := range cfg.Issues {
		if strings.HasPrefix(k, "new") {
			t.Errorf("issues.%s can hide existing violations", k)
		}
	}
}

func TestExhaustiveDiagnostics(t *testing.T) {
	const src = `package sample
type State string
const (A State = "a"; B State = "b"; C State = "c")
func Check(s State) {
	switch s { case A, B: return }
	switch s { case A, C: return; default: return }
}
var Moves = map[State][]State{B: {C}, C: {}}
`
	formatted, err := format.Source([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "sample.go")
	if err := os.WriteFile(file, formatted, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("golangci-lint", "run", "--config=.golangci.yml", "--color=never", file)
	cmd.Dir = "../.."
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("want exit 1 for two incomplete switches and an incomplete map, got %v (%v)\n%s", cmd.ProcessState, err, out)
	}
	for _, want := range []string{
		"missing cases in expression switch: C",
		"missing cases in expression switch: B",
		"missing keys in map literal: A",
	} {
		if !strings.Contains(string(out), want+" (exhaustive)") {
			t.Errorf("expected lint failure for %q, got:\n%s", want, out)
		}
	}
}

func TestNoExhaustiveOptOuts(t *testing.T) {
	ignore := regexp.MustCompile(`(?i)^[/ ]*nolint($| |:\s*([^,]*,\s*)*(all|exhaustive)\b)`)
	fset := token.NewFileSet()
	root := os.DirFS("../..")
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") && path != ".") {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		f, err := parser.ParseFile(fset, filepath.Join("../..", path), nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if ast.IsGenerated(f) && path == "internal/catalog/state_example.go" {
			t.Errorf("%s: generated files are excluded from lint", path)
		}
		for _, group := range f.Comments {
			for _, c := range group.List {
				dir, _ := ast.ParseDirective(c.Pos(), c.Text)
				if dir.Tool == "exhaustive" && dir.Name == "ignore" || ignore.MatchString(c.Text) {
					t.Errorf("%s: exhaustive must not be suppressed", fset.Position(c.Pos()))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Table name -> source constant -> destination constants, within one package.
type machines map[string]map[string][]string

// Stage 1 stub for the source reader.
func stateMachines(p *checkedPackage) (machines, []string) { return nil, nil }

func TestStateMachineSamples(t *testing.T) {
	const header = `package domain
type Phase string
const (Start Phase = "start"; Pause Phase = "pause"; End Phase = "end")
`
	for _, s := range []struct {
		name, src string
		want      machines
	}{
		{"two tables", `
var Moves = map[Phase][]Phase{Start: {Pause, End}, Pause: {Start}, End: {}}
type Light int
const (Off Light = iota; On)
var Toggle = map[Light][]Light{Off: {On}, On: {Off}}
var Other = map[string][]string{}
`, machines{
			"Moves":  {"Start": {"Pause", "End"}, "Pause": {"Start"}, "End": {}},
			"Toggle": {"Off": {"On"}, "On": {"Off"}},
		}},
		{"missing key", `var Moves = map[Phase][]Phase{Start: {Pause}, Pause: {End}}`, nil},
		{"undeclared target", `var Moves = map[Phase][]Phase{Start: {"other"}, Pause: {}, End: {}}`, nil},
		{"nonliteral table", `var Moves = make(map[Phase][]Phase)`, nil},
		{"computed destinations", `var next = []Phase{End}
var Moves = map[Phase][]Phase{Start: next, Pause: {}, End: {}}`, nil},
	} {
		t.Run(s.name, func(t *testing.T) {
			p, err := load(t).checkSource(platformDomain, header+s.src)
			if err != nil {
				t.Fatalf("the sample must compile: %v", err)
			}
			got, findings := stateMachines(p)
			if s.want == nil {
				if !strings.Contains(strings.Join(findings, "\n"), "Moves") {
					t.Errorf("want a finding for Moves, got %v", findings)
				}
			} else if len(findings) != 0 || !reflect.DeepEqual(got, s.want) {
				t.Errorf("got %v, findings %v; want %v", got, findings, s.want)
			}
		})
	}
}

func TestRepositoryStateMachines(t *testing.T) {
	makefile, err := os.ReadFile("../../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	_, check, _ := strings.Cut(string(makefile), "\ncheck:")
	check, _, _ = strings.Cut(check, "\n\n")
	for _, flags := range []string{"", " --build-tags integration,testlogin"} {
		if !strings.Contains(check, "\n\tcd backend && golangci-lint run"+flags+" ./...\n") {
			t.Errorf("make check must lint ./... with flags %q", flags)
		}
	}
	prog := load(t)
	want := map[string][]string{"Ready": {"Done"}, "Done": {}}
	var example map[string][]string
	for _, mp := range prog.packages {
		p, err := prog.checkDir(mp)
		if err != nil {
			t.Fatal(err)
		}
		got, findings := stateMachines(p)
		for _, f := range findings {
			t.Errorf("%s: %s", p.path, f)
		}
		if p.path == modulePath+"/internal/catalog" {
			obj := p.pkg.Scope().Lookup("ExampleTransitions")
			if obj == nil || filepath.Base(p.fset.PositionFor(obj.Pos(), false).Filename) != "state_example.go" {
				t.Error("go list must include ExampleTransitions from catalog/state_example.go")
			}
			example = got["ExampleTransitions"]
		}
	}
	if !reflect.DeepEqual(example, want) {
		t.Errorf("catalog.ExampleTransitions = %v, want %v", example, want)
	}
}
