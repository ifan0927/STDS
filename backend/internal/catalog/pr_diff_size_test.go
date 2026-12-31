package catalog_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// prDiffSize commits before, then after, and runs scripts/ci/pr-diff-size.sh on
// the second commit with limits of 3 code lines and 5 test lines. The maps go
// from path to line count; lines differ between files unless their paths share
// a base name.
func prDiffSize(t *testing.T, before, after map[string]int) (string, int) {
	t.Helper()
	script, err := filepath.Abs("../../../scripts/ci/pr-diff-size.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE":
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(message string, files map[string]int) {
		t.Helper()
		for path, lines := range files {
			name := filepath.Join(dir, path)
			if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
				t.Fatal(err)
			}
			content := strings.Repeat(filepath.Base(path)+"\n", lines)
			if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "--all")
		git("commit", "--no-gpg-sign", "--allow-empty", "-m", message)
	}
	git("init")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"),
		[]byte("gen/** linguist-generated=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commit("Base", before)
	base := git("rev-parse", "HEAD")
	for path := range before {
		if err := os.Remove(filepath.Join(dir, path)); err != nil {
			t.Fatal(err)
		}
	}
	commit("Change", after)

	cmd := exec.CommandContext(t.Context(), script, base, "3", "5")
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("pr-diff-size did not run: %v", err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func TestPRDiffSize(t *testing.T) {
	const codeError = "lines outside tests, over the 3-line limit"
	const testError = "lines of tests, over the 5-line limit"
	type files = map[string]int
	tests := []struct {
		name          string
		before, after files
		wantErrors    []string
	}{
		{"both at the limit", nil, files{"a.go": 3, "a_test.go": 5}, nil},
		{"too much code", nil, files{"a.go": 4}, []string{codeError}},
		{"documents count as code", nil, files{"a.go": 2, "docs/a.md": 2}, []string{codeError}},
		{"too many tests", nil, files{"a_test.go": 6}, []string{testError}},
		{"both too large", nil, files{"a.go": 4, "a_test.go": 6}, []string{codeError, testError}},
		{"test files", nil, files{
			"a_test.go": 1, "a.spec.ts": 1, "a.test.ts": 1, "a.test.mjs": 1, "a.e2e.ts": 1,
		}, nil},
		{"more test files", nil, files{
			"a.shots.ts": 1, "testdata/a.yaml": 1, "x/testdata/b.yaml": 1,
			"frontend/e2e/fixtures.ts": 1, "frontend/src/testing/page.ts": 1,
		}, nil},
		{"removed lines do not count", files{"a.go": 9, "a_test.go": 9}, files{"a.go": 1}, nil},
		{"renamed file does not count", files{"x/a.go": 9}, files{"y/a.go": 9}, nil},
		{"lines added to a renamed test", files{"x/a_test.go": 20}, files{"y/a_test.go": 26}, []string{testError}},
		{"generated files do not count", nil, files{"gen/a.go": 9}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, code := prDiffSize(t, tt.before, tt.after)
			if want := min(len(tt.wantErrors), 1); code != want {
				t.Fatalf("exit %d, want %d, output %q", code, want, out)
			}
			if got := strings.Count(out, "::error::"); got != len(tt.wantErrors) {
				t.Errorf("%d errors, want %d, output %q", got, len(tt.wantErrors), out)
			}
			for _, want := range tt.wantErrors {
				if !strings.Contains(out, want) {
					t.Errorf("output %q does not contain %q", out, want)
				}
			}
		})
	}
}
