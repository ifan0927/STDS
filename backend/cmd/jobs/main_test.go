package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

// jobsActor is the actor of every background job (docs/adr/0026).
const jobsActor = "system:jobs"

type fakeTx struct{}

func (fakeTx) InTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type fakePurger struct{ calls int }

func (p *fakePurger) DeleteBefore(context.Context, time.Time) (int64, error) {
	p.calls++
	return 7, nil
}

// logLines decodes the JSON log, one map per line.
func logLines(t *testing.T, log []byte) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for line := range bytes.Lines(log) {
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		lines = append(lines, m)
	}
	return lines
}

// Every operation declared with the actor system:jobs is run by this
// command, exactly once. A job that is declared and built but missing from
// jobs() would never run, and nothing else would notice.
func TestEveryJobIsRun(t *testing.T) {
	var want []string
	for action, x := range usecase.Exemptions() {
		if x.Actor == jobsActor {
			want = append(want, string(action))
		}
	}
	if len(want) == 0 {
		t.Fatalf("no operation is declared with the actor %s; the check is not looking at the jobs", jobsActor)
	}

	var log bytes.Buffer
	purger := &fakePurger{}
	deps := usecase.NewDeps(fakeTx{}, nil, nil, time.Now)
	if !runAll(t.Context(), slog.New(slog.NewJSONHandler(&log, nil)), jobs(platformapp.NewJobs(deps, purger))) {
		t.Errorf("a job failed:\n%s", log.String())
	}
	var ran []string
	for _, line := range logLines(t, log.Bytes()) {
		ran = append(ran, line["job"].(string))
	}
	slices.Sort(want)
	slices.Sort(ran)
	if !slices.Equal(ran, want) {
		t.Errorf("cmd/jobs ran %v, but the operations declared as %s are %v; list every one in jobs()", ran, jobsActor, want)
	}
	if purger.calls != 1 {
		t.Errorf("the purge ran %d times, want once", purger.calls)
	}
}

// A job that fails or panics does not stop the others, makes the whole run
// fail, and leaves no error text in the log.
func TestRunAllContinuesAfterAFailure(t *testing.T) {
	ok := func(context.Context) (int64, error) { return 3, nil }
	list := []job{
		{"first", func(context.Context) (int64, error) { return 0, errors.New("secret@estate.tw") }},
		{"second", func(context.Context) (int64, error) { panic("secret@estate.tw") }},
		{"third", ok},
	}
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))
	if runAll(t.Context(), logger, list) {
		t.Error("runAll reported success although two jobs failed")
	}
	if strings.Contains(log.String(), "secret") {
		t.Errorf("the log holds the text of an error:\n%s", log.String())
	}
	want := []map[string]any{
		{"level": "ERROR", "job": "first", "result": "failed", "processed": 0.0, "error_kind": "internal", "error_type": "*errors.errorString"},
		{"level": "ERROR", "job": "second", "result": "failed", "processed": 0.0, "error_kind": "panic"},
		{"level": "INFO", "job": "third", "result": "ok", "processed": 3.0},
	}
	lines := logLines(t, log.Bytes())
	if len(lines) != len(want) {
		t.Fatalf("%d log lines, want one per job:\n%s", len(lines), log.String())
	}
	for i, line := range lines {
		for key, value := range want[i] {
			if line[key] != value {
				t.Errorf("line %d: %s = %v, want %v", i+1, key, line[key], value)
			}
		}
		if _, ok := line["duration_ms"].(float64); !ok {
			t.Errorf("line %d has no duration_ms: %v", i+1, line)
		}
	}
	if !runAll(t.Context(), logger, []job{{"only", ok}}) {
		t.Error("runAll reported a failure although every job succeeded")
	}
}
