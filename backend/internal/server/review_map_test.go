package server_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func reviewMap(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	script, err := filepath.Abs("../../../scripts/ci/review-map.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), script, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("review-map did not run: %v", err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

type reviewSample struct {
	group, category string
	add, del        int
	paths           string // space-separated fixtures
}

// One summary line contains "GROUP N 檔 M 行" per group (additions plus deletions).
// Use ### GROUP or <details><summary>GROUP</summary> for collapsed groups.
// Each bullet is "- PATH CATEGORY +N -M" (binary +0 -0), except "- 產生檔 N 檔".
func checkReviewMap(t *testing.T, out string, samples []reviewSample) {
	t.Helper()
	type counts struct{ files, lines int }
	totals := map[string]counts{}
	want := map[string]string{}
	generated := 0
	for _, s := range samples {
		for _, path := range strings.Fields(s.paths) {
			c := totals[s.group]
			totals[s.group] = counts{c.files + 1, c.lines + s.add + s.del}
			if s.category == "產生檔" {
				generated++
				if strings.Contains(out, path) {
					t.Errorf("generated path exposed: %s", path)
				}
				continue
			}
			want[fmt.Sprintf("- %s %s +%d -%d", path, s.category, s.add, s.del)] = s.group
		}
	}
	if generated > 0 {
		want[fmt.Sprintf("- 產生檔 %d 檔", generated)] = "例行"
	}
	summary, body, _ := strings.Cut(out, "\n")
	for _, group := range []string{"細讀", "看變更處", "略讀", "例行"} {
		c := totals[group]
		part := fmt.Sprintf("%s %d 檔 %d 行", group, c.files, c.lines)
		if !strings.Contains(summary, part) {
			t.Errorf("missing %q in %q", part, summary)
		}
	}
	group := ""
	collapsed := false
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case "":
			continue
		case "### 細讀", "### 看變更處":
			if collapsed {
				t.Fatalf("unexpected collapsed heading: %s", line)
			}
			group = strings.TrimPrefix(line, "### ")
		case "<details><summary>略讀</summary>", "<details><summary>例行</summary>":
			if collapsed {
				t.Fatal("nested groups")
			}
			group = strings.TrimSuffix(strings.TrimPrefix(line, "<details><summary>"), "</summary>")
			collapsed = true
		case "</details>":
			group, collapsed = "", false
		default:
			if group == "" || want[line] != group {
				t.Errorf("unexpected entry in %q: %s", group, line)
			}
			delete(want, line)
		}
	}
	if collapsed || len(want) != 0 {
		t.Errorf("unclosed details: %t, missing entries: %v", collapsed, want)
	}
}

const lockAttrs = "backend/go.sum linguist-generated=true\nfrontend/package-lock.json linguist-generated=true\n"

func TestReviewMap(t *testing.T) {
	const old = "backend/internal/orders/domain/item.go"
	const changed = "backend/internal/orders/application/item_test.go"
	const removed = "frontend/old.spec.ts"
	const appended = "frontend/a.test.ts"
	const shot = "frontend/e2e/__screenshots__/page.png"
	const baseAttrs = lockAttrs + "docs/generated/* linguist-generated=true\n"
	rules := []reviewSample{
		{"細讀", "migration", 1, 0, "backend/migrations/001.sql"},
		{"細讀", "domain", 1, 0, "backend/internal/orders/domain/new_test.go"},
		{"細讀", "domain", 0, 1, old},
		{"細讀", "權限矩陣", 1, 0, "backend/internal/platform/application/usecase/permissions.go"},
		{"細讀", "架構規則", 1, 0, "backend/internal/catalog/rules_test.go"},
		{"細讀", "業務規則", 1, 0, "docs/rules/權限.md"},
		{"細讀", "CI", 1, 0, ".github/workflows/test.yml scripts/ci/check.sh Makefile mise.toml .gitattributes scripts/e2e.sh"},
		{"細讀", "lint 與工具設定", 1, 0, "backend/.golangci.yml frontend/eslint.config.js frontend/scripts/a.test.mjs api/vacuum.yaml api/oasdiff-severity.txt"},
		{"細讀", "lint 與工具設定", 1, 0, "backend/sqlc.yaml backend/internal/apigen/oapi-codegen.yaml frontend/tsconfig.json frontend/tsconfig.app.json frontend/angular.json"},
		{"細讀", "lint 與工具設定", 1, 0, "frontend/playwright.config.ts frontend/playwright.ui.config.ts frontend/orval.config.ts frontend/.prettierrc"},
		{"細讀", "agent 設定", 1, 0, ".claude/settings.json AGENTS.md docs/agents/coordinator.md"},
		{"看變更處", "合約", 1, 0, "api/openapi.yaml api/acknowledged-breaking-changes.txt"},
		{"看變更處", "截圖基準", 0, 0, shot},
		{"例行", "產生檔", 1, 0, "docs/generated/a.md docs/generated/b.test.ts"},
		{"例行", "新增的測試檔", 1, 0, "a_test.go a.spec.ts a.test.ts a.test.mjs a.e2e.ts a.shots.ts testdata/input x/testdata/input frontend/e2e/helper.ts"},
		{"略讀", "既有測試，只有新增行", 1, 0, appended},
		{"看變更處", "既有測試，有刪改行", 2, 1, changed},
		{"看變更處", "既有測試，有刪改行", 0, 0, "testdata/f.xlsx"},
		{"看變更處", "既有測試被刪除", 0, 1, removed},
		{"略讀", "application", 1, 0, "backend/internal/orders/application/item.go"},
		{"略讀", "SQL 查詢", 1, 0, "backend/internal/orders/infrastructure/postgres/queries/item.sql"},
		{"例行", "文件", 1, 0, "docs/flow.svg README.md"},
		{"略讀", "其餘", 1, 0, "item.go self.go backend/internal/a/b/domain/x.go x/Makefile x/api/a.txt x/e2e/a.txt x/docs/a.txt"},
		{"略讀", "其餘", 1, 1, "space.go"},
	}
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprintf("explicit=%t", explicit), func(t *testing.T) {
			r := newContractRepo(t)
			writeReviewFiles(r, map[string]string{".gitattributes": lockAttrs, "testdata/f.xlsx": "old\x00", old: "move\n", changed: "old\n", removed: "gone\n", appended: "keep\n", "space.go": "x\n"})
			r.git("switch", "-qc", "base")
			writeReviewFiles(r, map[string]string{".gitattributes": baseAttrs, "base-only.go": "base\n"})
			r.git("switch", "-q", "pr")
			r.git("rm", old, removed)
			files := map[string]string{".gitattributes": lockAttrs + "self.go linguist-generated=true\n", "item.go": "move\n", changed: "new\nmore\n", appended: "keep\nextra\n", "testdata/f.xlsx": "new\x00", shot: "\x89PNG\x00", "space.go": "x \n"}
			for _, s := range rules {
				for _, path := range strings.Fields(s.paths) {
					if s.add > 0 && files[path] == "" {
						files[path] = "added\n"
					}
				}
			}
			writeReviewFiles(r, files)
			args := []string{"base"}
			if explicit {
				r.git("switch", "-q", "base")
				args = append(args, "pr")
			}
			r.checkReview(t, rules, args...)
			r.git("config", "diff.relative", "true")
			r.dir = filepath.Join(r.dir, "backend")
			r.checkReview(t, rules, args...)
			writeReviewFiles(r, map[string]string{"a\n</details>\n@x": "text\n"})
			out, code := reviewMap(t, r.dir, "HEAD^")
			if code != 0 || strings.Count(out, "\n</details>\n") != 1 || !strings.Contains(out, "` $'backend/a\\n</details>\\n@x' `") {
				t.Fatalf("unsafe filename in report: %s", out)
			}
		})
	}
}

func writeReviewFiles(r contractRepo, files map[string]string) {
	r.t.Helper()
	for path, content := range files {
		name := filepath.Join(r.dir, path)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-qm", "sample")
}

func (r contractRepo) checkReview(t *testing.T, samples []reviewSample, args ...string) {
	t.Helper()
	out, code := reviewMap(t, r.dir, args...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	checkReviewMap(t, out, samples)
}

func TestReviewMapLocks(t *testing.T) {
	const sum, lock = "backend/go.sum", "frontend/package-lock.json"
	const mod, pkg = "backend/go.mod", "frontend/package.json"
	for _, manifest := range []string{"", mod, pkg} {
		t.Run("manifest="+manifest, func(t *testing.T) {
			r := newContractRepo(t)
			writeReviewFiles(r, map[string]string{".gitattributes": lockAttrs, sum: "old\n", lock: "old\n", mod: "old\n", pkg: "old\n"})
			files := map[string]string{sum: "new\n", lock: "new\n"}
			var samples []reviewSample
			if manifest != "" {
				files[manifest] = "new\n"
				samples = append(samples, reviewSample{"細讀", "相依套件清單", 1, 1, manifest})
			}
			for path, own := range map[string]string{sum: mod, lock: pkg} {
				group := "細讀"
				if manifest == own {
					group = "例行"
				}
				samples = append(samples, reviewSample{group, "鎖定檔", 1, 1, path})
			}
			writeReviewFiles(r, files)
			r.checkReview(t, samples, "HEAD^")
		})
	}
}

func TestReviewMapCannotCompare(t *testing.T) {
	for name, args := range map[string][]string{"missing": nil, "unknown": {"unknown"}, "outside": {"HEAD"}, "unrelated": {"other"}} {
		t.Run(name, func(t *testing.T) {
			r := newContractRepo(t)
			writeReviewFiles(r, map[string]string{"file": "base\n"})
			if name == "unrelated" {
				r.git("branch", "other", r.git("commit-tree", "HEAD^{tree}", "-m", "other"))
			}
			dir := r.dir
			if name == "outside" {
				dir = t.TempDir()
			}
			out, code := reviewMap(t, dir, args...)
			if code <= 0 || strings.TrimSpace(out) == "" || strings.Contains(out, "細讀") || strings.Contains(out, "看變更處") ||
				strings.Contains(out, "略讀") || strings.Contains(out, "例行") {
				t.Fatalf("expected a reason without a report, exit %d: %s", code, out)
			}
		})
	}
}
