package catalog_test

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Business rules and the tests that cover them (docs/adr/0025). A rule is a
// heading "LEASE-001 <title>" in docs/rules; a Go test refers to it by name.
// Until implementation, the title ends in （尚未實作） and no test may
// refer to the rule (docs/adr/0029).

const unimplemented = "尚未實作"
const ruleMarker = "（" + unimplemented + "）"

// ruleCodes are the rule ID prefixes, one per module.
var ruleCodes = map[string]string{"PLAT": "platform", "BILL": "billing", "LEASE": "leasing", "SCRIV": "scrivener"}

var (
	codes  = strings.Join(slices.Sorted(maps.Keys(ruleCodes)), "|")
	ruleID = regexp.MustCompile(`^(?:` + codes + `)-[0-9]{3}$`)
	// idLike finds what may be meant as a rule ID, well formed or not.
	idLike     = regexp.MustCompile(`(?i:` + codes + `)[-_][0-9]+|(?:` + codes + `) ?[0-9]+|[A-Z]{2,}[-_][0-9]+`)
	knownCode  = regexp.MustCompile(`^(?i:` + codes + `)[-_ 0-9]`)
	threeDigit = regexp.MustCompile(`[^0-9][0-9]{3}$`)
	mdHeading  = regexp.MustCompile(`^#{1,6}\s+(.*)$`)
	// lineStartID is an ID opening a paragraph, list item or table row.
	lineStartID = regexp.MustCompile(`^(?:[\s>*+|-]|[0-9]+\.\s)*((?:` + codes + `)-[0-9]+)`)
)

type businessRule struct {
	id, title, file string
	marked          bool
	tests           []string // "<package directory>.<test name>", sorted
}

// trackRules reads the rules from docs and the references to them from
// tests, both path to content, and returns every rule by ID and every
// violation of docs/adr/0025 and docs/adr/0029.
func trackRules(docs, tests map[string]string) (rules []businessRule, problems []string) {
	report := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	byID := map[string]*businessRule{}
	unheaded := map[string]string{}
	for _, file := range slices.Sorted(maps.Keys(docs)) {
		for i, line := range strings.Split(docs[file], "\n") {
			at := fmt.Sprintf("%s:%d", file, i+1)
			h := mdHeading.FindStringSubmatch(line)
			if h == nil {
				if m := lineStartID.FindStringSubmatch(line); m != nil {
					unheaded[m[1]] = at
				}
				continue
			}
			id, title, _ := strings.Cut(h[1], " ")
			title, marked := strings.CutSuffix(strings.TrimSpace(title), ruleMarker)
			switch title = strings.TrimSpace(title); {
			case ruleID.MatchString(id) && title != "" && byID[id] != nil:
				report("%s: rule %s is already defined in %s; IDs are never reused", at, id, byID[id].file)
			case ruleID.MatchString(id) && title != "":
				byID[id] = &businessRule{id: id, title: title, file: file, marked: marked}
			default:
				for _, loc := range idLike.FindAllStringIndex(h[1], -1) {
					if s := h[1][loc[0]:loc[1]]; knownCode.MatchString(s) || loc[0] == 0 && threeDigit.MatchString(s) {
						report("%s: heading %q: write a rule as \"<%s>-<three digits> <title>\"", at, h[1], codes)
						break
					}
				}
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(unheaded)) {
		if byID[id] == nil {
			report("%s: %s opens a line but is no rule: give each rule its own heading", unheaded[id], id)
		}
	}

	for _, r := range ruleReferences(tests) {
		switch rule := byID[r.id]; {
		case !ruleID.MatchString(r.id) && (knownCode.MatchString(r.id) || threeDigit.MatchString(r.id)):
			report("%s: %q: refer to a rule as LEASE_001 in a test function name, or LEASE-001 at the start of a subtest name", r.test, r.id)
		case !ruleID.MatchString(r.id): // SHA-1, ISO-8601
		case rule == nil:
			report("%s: there is no rule %s in docs/rules", r.test, r.id)
		case !slices.Contains(rule.tests, r.test):
			rule.tests = append(rule.tests, r.test)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		r := byID[id]
		switch {
		case strings.Contains(r.title, unimplemented):
			report("%s: rule %s: malformed marker: end the title with %s", r.file, id, ruleMarker)
		case r.marked && len(r.tests) > 0:
			report("%s: rule %s has a test: remove the marker %s", r.file, id, ruleMarker)
		case !r.marked && len(r.tests) == 0:
			report("%s: rule %s has no test: name one after it, see docs/adr/0025", r.file, id)
		}
		slices.Sort(r.tests)
		rules = append(rules, *r)
	}
	return rules, problems
}

// reference is an ID-like part of the name of a test function or subtest;
// in a function name, "_" stands for "-".
type reference struct{ test, id string }

// ruleReferences reads files, path to source. It type-checks each
// package's test files without their imports: enough to follow a subtest's
// name to the table it comes from, whatever the build tags.
func ruleReferences(files map[string]string) []reference {
	var refs []reference
	fset := token.NewFileSet()
	packages := map[string][]*ast.File{}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		f, err := parser.ParseFile(fset, file, files[file], parser.SkipObjectResolution)
		if err != nil {
			panic(err) // go vet runs first
		}
		key := path.Dir(file) + " " + f.Name.Name
		packages[key] = append(packages[key], f)
	}
	for _, key := range slices.Sorted(maps.Keys(packages)) {
		dir, _, _ := strings.Cut(key, " ")
		v := nameValues{exprs: map[types.Object][]ast.Expr{}, info: &types.Info{
			Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{},
		}}
		conf := types.Config{Error: func(error) {}} // imports are missing on purpose
		_, _ = conf.Check(dir, fset, packages[key], v.info)
		for _, f := range packages[key] {
			ast.Inspect(f, v.collect)
		}
		for _, f := range packages[key] {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Body == nil || strings.HasPrefix(fn.Name.Name, "Benchmark") {
					continue
				}
				test := dir + "." + fn.Name.Name
				if fn.Recv == nil && (strings.HasPrefix(fn.Name.Name, "Test") || strings.HasPrefix(fn.Name.Name, "Fuzz")) {
					for _, id := range idLike.FindAllString(fn.Name.Name, -1) {
						refs = append(refs, reference{test, strings.Replace(id, "_", "-", 1)})
					}
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok || len(call.Args) != 2 {
						return true
					}
					if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Run" {
						return true
					}
					for _, s := range v.strings(call.Args[0], nil) {
						if loc := idLike.FindStringIndex(s); loc != nil && loc[0] == 0 {
							refs = append(refs, reference{test + "/" + s, s[:loc[1]]})
						}
					}
					return true
				})
			}
		}
	}
	return refs
}

// nameValues knows which expressions a package gives its variables and
// struct fields.
type nameValues struct {
	info  *types.Info
	exprs map[types.Object][]ast.Expr
}

func (v nameValues) add(target ast.Expr, value ast.Expr) {
	if id, ok := target.(*ast.Ident); ok {
		if obj := cmp.Or(v.info.Defs[id], v.info.Uses[id]); obj != nil {
			v.exprs[obj] = append(v.exprs[obj], value)
		}
	}
}

func (v nameValues) collect(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.AssignStmt:
		for i := range n.Lhs {
			if len(n.Lhs) == len(n.Rhs) {
				v.add(n.Lhs[i], n.Rhs[i])
			}
		}
	case *ast.ValueSpec:
		for i := range n.Values {
			if len(n.Names) == len(n.Values) {
				v.add(n.Names[i], n.Values[i])
			}
		}
	case *ast.RangeStmt:
		// Resolved in strings: the range variable stands for n.X's elements.
		if n.Key != nil {
			v.add(n.Key, &ast.IndexExpr{X: n.X, Index: n.Key})
		}
		if n.Value != nil {
			v.add(n.Value, &ast.IndexExpr{X: n.X})
		}
	case *ast.CompositeLit:
		t := v.info.Types[n].Type
		if t == nil {
			return true
		}
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = p.Elem()
		}
		if s, ok := t.Underlying().(*types.Struct); ok {
			for i, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					v.add(kv.Key, kv.Value)
				} else if i < s.NumFields() {
					v.exprs[s.Field(i)] = append(v.exprs[s.Field(i)], e)
				}
			}
		}
	}
	return true
}

// strings returns the texts e may start with, as far as the source tells.
func (v nameValues) strings(e ast.Expr, seen []types.Object) []string {
	if c := v.info.Types[e].Value; c != nil && c.Kind() == constant.String {
		return []string{constant.StringVal(c)}
	}
	var out []string
	switch e := e.(type) {
	case *ast.BinaryExpr:
		return v.strings(e.X, seen)
	case *ast.CallExpr: // fmt.Sprintf("LEASE-001 %s", ...)
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Sprintf" && len(e.Args) != 0 {
			return v.strings(e.Args[0], seen)
		}
	case *ast.SelectorExpr:
		return v.strings(e.Sel, seen)
	case *ast.IndexExpr: // a range variable, see collect
		lits := []ast.Expr{e.X}
		if id, ok := e.X.(*ast.Ident); ok {
			lits = v.exprs[v.info.Uses[id]]
		}
		for _, l := range lits {
			lit, ok := l.(*ast.CompositeLit)
			if !ok {
				continue
			}
			for _, elt := range lit.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok && e.Index != nil {
					elt = kv.Key
				} else if ok {
					elt = kv.Value
				}
				out = append(out, v.strings(elt, seen)...)
			}
		}
	case *ast.Ident:
		obj := cmp.Or(v.info.Uses[e], v.info.Defs[e])
		if obj == nil || slices.Contains(seen, obj) {
			return nil
		}
		for _, value := range v.exprs[obj] {
			out = append(out, v.strings(value, append(seen, obj))...)
		}
	}
	return out
}

// readTree returns the files under root whose names end in suffix, by path
// relative to root.
func readTree(root, suffix string) map[string]string {
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(file, suffix) {
			return err
		}
		content, err := os.ReadFile(filepath.Join(root, file))
		files[file] = string(content)
		return err
	})
	if err != nil {
		panic(err)
	}
	return files
}

func repositoryRules() ([]businessRule, []string) {
	return trackRules(readTree("../../../docs/rules", ".md"), readTree("../..", "_test.go"))
}

func ruleTestsBody() string {
	rules, _ := repositoryRules() // TestBusinessRules reports the problems
	return renderRuleTests(rules)
}

func renderRuleTests(rules []businessRule) string {
	if len(rules) == 0 {
		return "目前沒有任何業務規則。\n"
	}
	var rows [][]string
	for _, r := range rules {
		tests := strings.Join(r.tests, "\n")
		if r.marked {
			tests = unimplemented
		}
		rows = append(rows, []string{"[" + r.id + "](<../rules/" + r.file + ">)", r.title, tests})
	}
	return table([]string{"規則", "標題", "測試"}, rows)
}

func TestRuleTestsTable(t *testing.T) {
	rules, _ := trackRules(
		map[string]string{"a.md": "## LEASE-002 押金（尚未實作）\n## LEASE-001 租期不可重疊"},
		map[string]string{"internal/x/a_test.go": "package x\nfunc TestLEASE_001_NoOverlap(t *testing.T) {}"},
	)
	const want = `| 規則 | 標題 | 測試 |
| --- | --- | --- |
| [LEASE-001](<../rules/a.md>) | 租期不可重疊 | internal/x.TestLEASE_001_NoOverlap |
| [LEASE-002](<../rules/a.md>) | 押金 | 尚未實作 |
`
	if got := renderRuleTests(rules); got != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

func TestBusinessRules(t *testing.T) {
	if len(readTree("../..", "_test.go")) == 0 {
		t.Fatal("found no tests; the check is not looking at the code")
	}
	if got, want := slices.Sorted(maps.Values(ruleCodes)), slices.Sorted(maps.Keys(upstream)); !slices.Equal(got, want) {
		t.Errorf("rule codes cover modules %v, want %v", got, want)
	}
	_, problems := repositoryRules()
	for _, p := range problems {
		t.Error(p)
	}
}

func TestBusinessRuleSamples(t *testing.T) {
	const doc = "# 租賃規則\n\n## 押金與 2 個月\n\n### LEASE-001 租期不可重疊\n\n見 LEASE-009。\n"
	const marked = "## LEASE-001 租期不可重疊（尚未實作）\n"
	const covered = `func TestLEASE_001_NoOverlap(t *testing.T) {}`
	tests := []struct {
		name, doc, test string
		want            string // part of the only problem; empty means clean
	}{
		{"function name", doc, covered, ""},
		{"function name, ID last", doc, `func TestOverlap_LEASE_001(t *testing.T) {}`, ""},
		{"literal", doc, `func TestA(t *testing.T) { t.Run("LEASE-001 overlap", f) }`, ""},
		{"constant and concatenation", doc, `const id = "LEASE-001"
			func TestA(t *testing.T) { t.Run(id+x(), f) }`, ""},
		{"format", doc, `func TestA(t *testing.T) { t.Run(fmt.Sprintf("LEASE-001 %d", 1), f) }`, ""},
		{"table, keyed", doc, `func TestA(t *testing.T) {
			for _, tt := range []struct{ n int; name string }{{name: "LEASE-001"}} { t.Run(tt.name, f) } }`, ""},
		{"table, positional", doc, `type c struct { n int; name string }
			var cases = []*c{{1, "LEASE-001"}}
			func TestA(t *testing.T) { for _, tt := range cases { t.Run(tt.name, f) } }`, ""},
		{"map key", doc, `func TestA(t *testing.T) {
			m := map[string]int{"LEASE-001": 1}
			for name := range m { t.Run(name, f) } }`, ""},
		{"slice element", doc, `func TestA(t *testing.T) { for _, n := range []string{"LEASE-001"} { t.Run(n, f) } }`, ""},
		{"unrelated numbers", doc, covered + `
			func TestSHA_1(t *testing.T) { t.Run("ISO-8601 dates", f); t.Run("lease 2", f) }`, ""},

		{"marked without test", marked, "", ""},
		{"marked with function", marked, covered, "remove the marker"},
		{"marked with subtest", marked, `func TestA(t *testing.T) { t.Run("LEASE-001 overlap", f) }`, "remove the marker"},
		{"body only", "## LEASE-001 租期不可重疊\n\n（尚未實作）", "", "rule LEASE-001 has no test"},
		{"covered then marked", "## LEASE-001 租期不可重疊\n## LEASE-002 押金（尚未實作）", covered, ""},
		{"marked then uncovered", marked + "## LEASE-002 押金", "", "rule LEASE-002 has no test"},
		{"marker without title", "## LEASE-001 （尚未實作）", "", "three digits"},
		{"half-width marker", "## LEASE-001 租期不可重疊(尚未實作)", covered, "malformed marker"},
		{"marker before end", "## LEASE-001 租期（尚未實作）不可重疊", covered, "malformed marker"},

		{"marked with two references", marked, covered + "\nfunc TestLEASE_001_Again(t *testing.T) {}", "rule LEASE-001 has a test: remove the marker"},
		{"repeated marker without test", "## LEASE-001 租期（尚未實作）（尚未實作）", "", "malformed marker"},

		{"half-width marker without test", "## LEASE-001 租期不可重疊(尚未實作)", "", "malformed marker"},
		{"repeated marker with test", "## LEASE-001 租期（尚未實作）（尚未實作）", covered, "malformed marker"},
		{"marked with trailing spaces", "## LEASE-001 租期（尚未實作）  \n", "", ""},
		{"marked with CRLF", "## LEASE-001 租期（尚未實作）\r\n", "", ""},
		{"duplicate marked second", doc + marked, covered, "already defined"},
		{"duplicate marked first", marked + doc, "", "already defined"},

		{"no test", doc, `func TestA(t *testing.T) {}`, "rule LEASE-001 has no test"},
		{"named outside a test name", doc, `func TestA(t *testing.T) { t.Log("LEASE-001") }
			func BenchmarkLEASE_001(b *testing.B) { b.Run("LEASE-001", f) }`, "rule LEASE-001 has no test"},
		{"ID not at the start of the subtest", doc, `func TestA(t *testing.T) { t.Run("overlap LEASE-001", f) }`, "rule LEASE-001 has no test"},
		{"unknown rule, function", doc, covered + "\nfunc TestLEASE_002(t *testing.T) {}", "no rule LEASE-002"},
		{"unknown rule, subtest", "", `func TestA(t *testing.T) { for _, c := range []struct{ name string }{{"BILL-001"}} { t.Run(c.name, f) } }`, "no rule BILL-001"},
		{"defined twice", doc + "## LEASE-001 又一條\n", covered, "already defined"},
		{"two digits in a heading", "## LEASE-01 標題", "", "three digits"},
		{"lower case heading", "## lease-001 標題", "", "three digits"},
		{"unknown module code", "## RENT-001 標題", "", "three digits"},
		{"no title", "## LEASE-001", "", "three digits"},
		{"full-width colon", "## LEASE-001：標題", "", "three digits"},
		{"rule without a heading", "- **LEASE-001** 標題", "", "its own heading"},
		{"four digits in a function", doc, covered + "\nfunc TestLEASE_0010(t *testing.T) {}", "refer to a rule as"},
		{"underscore in a subtest", doc, covered + "\n" + `func TestA(t *testing.T) { t.Run("LEASE_001", f) }`, "refer to a rule as"},
		{"unknown module code in a subtest", doc, covered + "\n" + `func TestA(t *testing.T) { t.Run("RENT-001", f) }`, "refer to a rule as"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, problems := trackRules(map[string]string{"a.md": tt.doc},
				map[string]string{"internal/x/a_test.go": "package x\nimport (\"fmt\"; \"testing\")\n" + tt.test})
			if tt.want == "" && len(problems) != 0 || tt.want != "" && (len(problems) != 1 || !strings.Contains(problems[0], tt.want)) {
				t.Errorf("problems %q, want %q", problems, tt.want)
			}
		})
	}
}
