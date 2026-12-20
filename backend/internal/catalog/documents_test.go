package catalog_test

import (
	"cmp"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/catalog"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// Generated documents (docs/adr/0023). `make generate` runs
// TestGeneratedDocuments with -update to rewrite the files; every other run
// compares them with what the code says now.

var update = flag.Bool("update", false, "rewrite docs/generated instead of comparing it")

// document is one Markdown file in docs/generated. body must return the
// same text on every run: sort whatever comes from a map.
type document struct {
	file, title, source string
	body                func() string
}

var documents = []document{
	{"error-codes.md", "錯誤碼清單", "各模組 domain 層以 `domain.Define` 登記的錯誤碼", errorCodesBody},
	{"permission-matrix.md", "權限矩陣表", "`backend/internal/platform/application/usecase/permissions.go`", permissionsBody},
	{"rule-tests.md", "規則與測試對照表", "`docs/rules/` 的規則標題與 `backend/` 的 Go 測試名稱", ruleTestsBody},
	{"state-diagrams.md", "狀態流程圖", "`backend/` 各套件的狀態轉換表", stateDiagramsBody},
}

func (d document) render() string {
	return "# " + d.title + "\n\n> 本檔由 `make generate` 產生，請勿手動修改。來源：" + d.source + "。\n\n" + d.body()
}

// stale says what to do when the file at path does not hold want, or
// returns "" when it does.
func stale(path, want string) string {
	got, err := os.ReadFile(path)
	if err != nil {
		return err.Error() + ": run `make generate` and commit the result"
	}
	if string(got) != want {
		return path + " is out of date or was edited by hand: run `make generate` and commit the result"
	}
	return ""
}

func TestGeneratedDocuments(t *testing.T) {
	for _, d := range documents {
		path := filepath.Join("..", "..", "..", "docs", "generated", d.file)
		want := d.render()
		if *update {
			if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
				t.Error(err)
			}
			continue
		}
		if problem := stale(path, want); problem != "" {
			t.Error(problem)
		}
	}
}

func TestStaleDocumentSamples(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.md")
	if got := stale(path, "a\n"); !strings.Contains(got, "make generate") {
		t.Errorf("missing file: got %q, want a hint to run make generate", got)
	}
	if err := os.WriteFile(path, []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := stale(path, "a\n"); got != "" {
		t.Errorf("current file: got %q, want no problem", got)
	}
	if got := stale(path, "b\n"); !strings.Contains(got, "make generate") {
		t.Errorf("outdated file: got %q, want a hint to run make generate", got)
	}
}

// table renders a Markdown table; cells may hold any text.
func table(header []string, rows [][]string) string {
	escape := strings.NewReplacer("|", `\|`, "\n", "<br>")
	var b strings.Builder
	line := func(cells []string) {
		for _, c := range cells {
			b.WriteString("| " + escape.Replace(c) + " ")
		}
		b.WriteString("|\n")
	}
	line(header)
	line(slices.Repeat([]string{"---"}, len(header)))
	for _, r := range rows {
		line(r)
	}
	return b.String()
}

func TestTableEscapesCells(t *testing.T) {
	got := table([]string{"h1", "h2"}, [][]string{{"a|b", "c\nd"}})
	if want := "| h1 | h2 |\n| --- | --- |\n| a\\|b | c<br>d |\n"; got != want {
		t.Errorf("table() = %q, want %q", got, want)
	}
}

func code[T ~string](s T) string { return "`" + string(s) + "`" }

// The exhaustive linter fails when a constant is missing from these names.
var (
	kindNames = map[domain.Kind]string{
		domain.KindInvalid:         "輸入不符規則",
		domain.KindNotFound:        "找不到",
		domain.KindConflict:        "目前狀態不允許",
		domain.KindForbidden:       "沒有權限",
		domain.KindUnauthenticated: "未登入",
		domain.KindInternal:        "系統錯誤",
	}
	auditNames = map[usecase.AuditRule]string{
		usecase.Audited:    "是",
		usecase.NotAudited: "否",
	}
	exemptKindNames = map[usecase.ExemptKind]string{
		usecase.ExemptUnauthenticated: "未登入",
		usecase.ExemptSystem:          "系統",
	}
)

func errorCodesBody() string {
	codes := catalog.ErrorCodes()
	slices.SortFunc(codes, func(a, b domain.Code) int { return cmp.Compare(a.ID(), b.ID()) })
	var rows [][]string
	for _, c := range codes {
		rows = append(rows, []string{code(c.ID()), kindNames[c.Kind()], c.Message()})
	}
	return table([]string{"錯誤碼", "種類", "訊息"}, rows)
}

func permissionsBody() string {
	matrix, exemptions := usecase.Matrix(), usecase.Exemptions()
	var allowed, exempt [][]string
	for _, a := range slices.Sorted(maps.Keys(matrix)) {
		p := matrix[a]
		who := "所有登入者"
		if !p.AllActors {
			var roles []string
			for _, r := range p.Roles {
				roles = append(roles, code(r))
			}
			who = strings.Join(roles, "、")
		}
		allowed = append(allowed, []string{code(a), who, auditNames[p.Audit]})
	}
	for _, a := range slices.Sorted(maps.Keys(exemptions)) {
		x := exemptions[a]
		actor := "無"
		if x.Actor != "" {
			actor = code(x.Actor)
		}
		exempt = append(exempt, []string{code(a), exemptKindNames[x.Kind], auditNames[x.Audit], actor})
	}
	return "## 操作\n\n" + table([]string{"操作", "可執行角色", "稽核"}, allowed) +
		"\n## 例外操作\n\n以下操作不檢查權限。\n\n" + table([]string{"操作", "類別", "稽核", "執行者"}, exempt)
}
