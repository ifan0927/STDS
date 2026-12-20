//go:build integration

package main

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"stds/backend/internal/platform/infrastructure/postgres"
)

// The built command, with DATABASE_URL as its only setting, purges expired
// keys and exits 0; when the job fails it exits 1. It runs in a schema of
// its own: it purges by the real clock, and other tests running in parallel
// on this database save keys dated days ago that must stay.
func TestCommandOnPostgres(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	pool, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`DROP SCHEMA IF EXISTS jobs_command_test CASCADE`)
	mustExec(`CREATE SCHEMA jobs_command_test`)
	defer mustExec(`DROP SCHEMA jobs_command_test CASCADE`)
	mustExec(`CREATE TABLE jobs_command_test.platform_idempotency_key (LIKE public.platform_idempotency_key INCLUDING ALL)`)
	for key, age := range map[string]time.Duration{"expired": 25 * time.Hour, "recent": time.Hour} {
		mustExec(`INSERT INTO jobs_command_test.platform_idempotency_key (actor_id, key, action, request_hash, result, created_at)
			VALUES ('jobs-test', $1, 'platform.user.create', '\x00', '{}', $2)`, key, time.Now().Add(-age))
	}

	binary := filepath.Join(t.TempDir(), "jobs")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	// command runs the binary with its tables looked up in schema only.
	command := func(schema string) (map[string]any, int) {
		t.Helper()
		u, err := url.Parse(databaseURL)
		if err != nil {
			t.Fatal("DATABASE_URL does not parse")
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		cmd := exec.CommandContext(t.Context(), binary)
		cmd.Env = []string{"DATABASE_URL=" + u.String()}
		out, err := cmd.Output()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		lines := logLines(t, out)
		if len(lines) != 1 {
			t.Fatalf("%d log lines, want one for the one job:\n%s", len(lines), out)
		}
		return lines[0], cmd.ProcessState.ExitCode()
	}

	line, code := command("jobs_command_test")
	if code != 0 || line["result"] != "ok" || line["processed"] != 1.0 {
		t.Errorf("exit code %d, log %v; want 0 and one key purged", code, line)
	}
	var left string
	if err := pool.QueryRow(t.Context(), `SELECT string_agg(key, ',') FROM jobs_command_test.platform_idempotency_key`).Scan(&left); err != nil || left != "recent" {
		t.Errorf("keys left = %q, %v; want only the recent one", left, err)
	}

	// A schema without the table: the job reaches the database and fails.
	line, code = command("jobs_command_test_missing")
	if code != 1 || line["result"] != "failed" || line["error_kind"] != "db:42P01" {
		t.Errorf("exit code %d, log %v; want 1 and a failed job", code, line)
	}
}
