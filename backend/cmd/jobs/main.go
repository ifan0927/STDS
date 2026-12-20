// Command jobs runs every background job once and exits (docs/adr/0026).
// Something outside, such as a Kubernetes CronJob, starts it on a schedule.
//
// Its only setting is DATABASE_URL, the PostgreSQL connection string.
//
// Every job runs even when another one fails. The log has one line per job.
// The exit code is 1 when any job failed or none could start.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	if !run(logger, os.Getenv("DATABASE_URL")) {
		os.Exit(1)
	}
}

// run connects to the database, runs the jobs, and reports whether all of
// them succeeded.
func run(logger *slog.Logger, databaseURL string) bool {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if databaseURL == "" {
		logger.Error("jobs not started: DATABASE_URL is not set")
		return false
	}
	pool, err := postgres.Open(ctx, databaseURL)
	if err != nil {
		logger.Error("jobs not started: the database is not available", errorAttrs(err)...)
		return false
	}
	defer pool.Close()
	keys := postgres.IdempotencyStore{}
	deps := usecase.NewDeps(postgres.TxRunner{Pool: pool}, postgres.AuditWriter{Pool: pool}, keys, time.Now)
	return runAll(ctx, logger, jobs(platformapp.NewJobs(deps, keys)))
}

// job is one background job. run returns how many records it processed.
type job struct {
	name string
	run  func(ctx context.Context) (int64, error)
}

// jobs lists every job. TestEveryJobIsRun fails when one is missing.
func jobs(app *platformapp.Jobs) []job {
	return []job{
		newJob(app.PurgeIdempotencyKeys),
	}
}

// newJob names the job after the operation it runs, so the list cannot
// name one operation and run another.
func newJob(op usecase.Exempt[struct{}, int64]) job {
	return job{
		name: string(op.Action()),
		run:  func(ctx context.Context) (int64, error) { return op.Execute(ctx, struct{}{}) },
	}
}

// runAll runs the jobs one after another, logs one line for each, and
// reports whether all of them succeeded.
func runAll(ctx context.Context, logger *slog.Logger, list []job) bool {
	ok := true
	for _, j := range list {
		start := time.Now()
		n, err := runOne(ctx, j)
		attrs := []any{"job", j.name, "processed", n, "duration_ms", time.Since(start).Milliseconds()}
		if err != nil {
			ok = false
			logger.Error("job finished", append(append(attrs, "result", "failed"), errorAttrs(err)...)...)
			continue
		}
		logger.Info("job finished", append(attrs, "result", "ok")...)
	}
	return ok
}

// panicError is a panic in a job. It keeps the stack but not the panic
// value, which may hold personal data.
type panicError struct{ stack string }

func (panicError) Error() string { return "the job panicked" }

// runOne runs one job and turns a panic into an error, so that the jobs
// after it still run.
func runOne(ctx context.Context, j job) (n int64, err error) {
	defer func() {
		if recover() != nil {
			n, err = 0, panicError{stack: string(debug.Stack())}
		}
	}()
	return j.run(ctx)
}

// errorAttrs describes err for the log by its kind and innermost Go type,
// never its message: that may hold personal data or the database password
// (docs/adr/0014).
func errorAttrs(err error) []any {
	var sqlErr interface{ SQLState() string }
	var panicked panicError
	kind := "internal"
	switch {
	case errors.As(err, &panicked):
		return []any{"error_kind", "panic", "stack", panicked.stack}
	case len(domain.AsErrors(err)) > 0:
		kind = domain.AsErrors(err)[0].Code.ID()
	case errors.As(err, &sqlErr):
		kind = "db:" + sqlErr.SQLState()
	case errors.Is(err, context.DeadlineExceeded):
		kind = "timeout"
	case errors.Is(err, context.Canceled):
		kind = "canceled"
	}
	for next := errors.Unwrap(err); next != nil; next = errors.Unwrap(err) {
		err = next
	}
	return []any{"error_kind", kind, "error_type", fmt.Sprintf("%T", err)}
}
