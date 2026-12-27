package catalog_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func noNewSkips(t *testing.T, file, before, after string) (string, int) {
	t.Helper()
	script, err := filepath.Abs("../../../scripts/ci/no-new-skips.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	commit := func(message, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", file)
		git("commit", "--no-gpg-sign", "-m", message)
	}
	commit("Base", before)
	base := git("rev-parse", "HEAD")
	commit("Change tests", after)

	cmd := exec.CommandContext(t.Context(), script, base)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("no-new-skips did not run: %v", err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func TestNoNewSkips(t *testing.T) {
	const skipped = "test." + "skip('example', () => {});\n"
	const goSkipped = "t." + "Skip()\n"
	const ordinary = "test('example', () => {});\n"
	tests := []struct {
		name, file, before, after string
		wantCode                  int
	}{
		{"mjs", "sample.test.mjs", "", skipped, 1},
		{"go", "sample_test.go", "", goSkipped, 1},
		{"spec", "sample.spec.ts", "", skipped, 1},
		{"test", "sample.test.ts", "", skipped, 1},
		{"e2e", "sample.e2e.ts", "", skipped, 1},
		{"ordinary test", "sample.test.mjs", "", ordinary, 0},
		{"remove skipped test", "sample.test.mjs", skipped, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, code := noNewSkips(t, tt.file, tt.before, tt.after)
			if code != tt.wantCode {
				t.Fatalf("exit %d, want %d, output %q", code, tt.wantCode, out)
			}
			if tt.wantCode == 1 && !strings.Contains(out, "+"+tt.after) {
				t.Errorf("output %q does not list added line %q", out, tt.after)
			}
		})
	}
}
