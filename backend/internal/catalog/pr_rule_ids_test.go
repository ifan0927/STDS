package catalog_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// prRuleIDs runs scripts/ci/pr-rule-ids.sh on a pull request description,
// in a directory whose docs/rules holds a rule per module, a marked rule,
// and text that only looks like rules.
func prRuleIDs(t *testing.T, body string) (string, int) {
	t.Helper()
	script, err := filepath.Abs("../../../scripts/ci/pr-rule-ids.sh")
	if err != nil {
		t.Fatal(err)
	}
	rules := "# 規則\n\n## LEASE-002\n\n見 LEASE-003。\n"
	for code := range ruleCodes {
		rules += "\n### " + code + "-001 標題\n"
	}
	rules += "\n## LEASE-004 押金（尚未實作）\n"
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs", "rules"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "rules", "規則.md"), []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PR_BODY="+body)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("pr-rule-ids did not run: %v", err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func TestPRRuleIDs(t *testing.T) {
	template, err := os.ReadFile("../../../.github/pull_request_template.md")
	if err != nil {
		t.Fatal(err)
	}
	// in puts content in the section, between two others.
	in := func(content string) string {
		return "Closes #1\n\n## 變更摘要\n\nLEASE-999\n\n## 涉及的規則編號\n\n" + content + "\n\n## 驗收對照\n\n無\n"
	}
	var every []string
	for code := range ruleCodes {
		every = append(every, code+"-001")
	}
	tests := []struct {
		name, body string
		want       string // part of the error; empty means it passes
	}{
		{"none", in("無"), ""},
		{"none after a comment", in("<!-- 例如 LEASE-999\n第二行 -->\n無"), ""},
		{"CRLF from the web editor", strings.ReplaceAll(in("無"), "\n", "\r\n"), ""},
		{"one rule of every module", in(strings.Join(every, "、")), ""},
		{"marked rule", in("LEASE-004"), ""},
		{"list", in("- `LEASE-001`\n* BILL-001, PLAT-001"), ""},
		{"last section", "## 涉及的規則編號\nLEASE-001", ""},
		{"comment marker quoted before the section", "用 `<!--` 註解\n" + in("無"), ""},
		{"template, filled in", strings.Replace(string(template), "CI 會檢查。 -->", "-->\n無", 1), ""},

		{"no description", "", "section is missing"},
		{"no section", "## 變更摘要\n\n涉及的規則編號：無\n", "section is missing"},
		{"section in a comment", "<!--\n" + in("無") + "-->", "section is missing"},
		{"section in a code block", "```\n" + in("無") + "```\n", "section is missing"},
		{"empty", in(""), "section is empty"},
		{"only a comment", in("<!-- 無 -->"), "section is empty"},
		{"only a list marker", in("-"), "section is empty"},
		{"template, unchanged", string(template), "section is empty"},
		{"other text", in("沒有"), `"沒有" is neither`},
		{"ID with a title", in("LEASE-001 標題"), `"標題" is neither`},
		{"two digits", in("LEASE-01"), `"LEASE-01" is neither`},
		{"lower case", in("lease-001"), `"lease-001" is neither`},
		{"unknown module", in("RENT-001"), `"RENT-001" is neither`},
		{"file pattern", in("LEASE-001 docs/*"), `"docs/*" is neither`},
		{"unknown rule", in("LEASE-001、LEASE-999"), "no rule LEASE-999"},
		{"heading without a title", in("LEASE-002"), "no rule LEASE-002"},
		{"only mentioned in docs/rules", in("LEASE-003"), "no rule LEASE-003"},
		{"none next to an ID", in("無\nLEASE-001"), "next to rule IDs"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, code := prRuleIDs(t, tt.body)
			if tt.want == "" && code != 0 || tt.want != "" && (code != 1 || !strings.Contains(out, "::error::") || !strings.Contains(out, tt.want)) {
				t.Errorf("exit %d, output %q; want %q", code, out, tt.want)
			}
		})
	}
}
