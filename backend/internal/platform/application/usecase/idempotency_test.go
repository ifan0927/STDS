package usecase_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// These tests prove the idempotency guarantees with the minimal write use
// case from env.writer: it inserts a row and writes an audit entry, so the
// committed rows and audit entries count how often it really ran.

func TestIdempotentResendDoesNotRunAgain(t *testing.T) {
	e := newEnv()
	uc := e.writer()

	first, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
	if err != nil {
		t.Fatal(err)
	}

	if second != first || first != (receipt{Row: "r1", Run: 1}) {
		t.Errorf("first = %+v, resend = %+v; want both the first run's result", first, second)
	}
	got := e.db.committed()
	if e.runs != 1 || !slices.Equal(got.rows, []string{"r1"}) || len(got.audit) != 1 || got.keys != 1 {
		t.Errorf("body runs = %d, rows = %v, audit entries = %d, keys = %d; want one of each",
			e.runs, got.rows, len(got.audit), got.keys)
	}
	assertNoMisuse(t, e.db)
}

// A resend is judged by the actor's current roles, before the key is even
// looked at: losing the role ends access to the saved result.
func TestIdempotentResendChecksCurrentPermission(t *testing.T) {
	e := newEnv()
	uc := e.writer()
	if _, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1"); err != nil {
		t.Fatal(err)
	}
	txsBefore := e.db.committed().txs

	demoted := usecase.Actor{UserID: admin.UserID}
	out, err := uc.ExecuteIdempotent(context.Background(), demoted, "k1", "r1")

	if !isCode(err, domain.ErrForbidden) || out != (receipt{}) {
		t.Errorf("resend without the role = %+v, %v; want nothing and forbidden", out, err)
	}
	if got := e.db.committed(); got.txs != txsBefore || e.runs != 1 {
		t.Errorf("transactions = %d (was %d), body runs = %d; want the refusal before any transaction", got.txs, txsBefore, e.runs)
	}
}

// An AllActors action has no role to lose, but a resend still passes the
// checks before the key is looked at: the same person gets the saved
// result, and a caller who is not logged in gets nothing.
func TestIdempotentResendOfAllActorsActionChecksActorAgain(t *testing.T) {
	e := newEnv()
	uc := e.ownWriter()
	first, err := uc.ExecuteIdempotent(context.Background(), nobody, "k1", "r1")
	if err != nil {
		t.Fatal(err)
	}

	again, err := uc.ExecuteIdempotent(context.Background(), nobody, "k1", "r1")
	if err != nil || again != first || e.runs != 1 {
		t.Errorf("resend by the same actor = %+v, %v after %d runs; want %+v from the first run only", again, err, e.runs, first)
	}
	txsBefore := e.db.committed().txs

	out, err := uc.ExecuteIdempotent(context.Background(), usecase.Actor{}, "k1", "r1")

	if !isCode(err, domain.ErrUnauthenticated) || out != (receipt{}) {
		t.Errorf("resend without a UserID = %+v, %v; want nothing and unauthenticated", out, err)
	}
	if got := e.db.committed(); got.txs != txsBefore || e.runs != 1 {
		t.Errorf("transactions = %d (was %d), body runs = %d; want the refusal before any transaction", got.txs, txsBefore, e.runs)
	}
	assertNoMisuse(t, e.db)
}

// While the first request is running, a second one with the same key is
// refused instead of running the use case again.
func TestIdempotentConcurrentResendDoesNotRunAgain(t *testing.T) {
	e := newEnv()
	started, release := make(chan struct{}), make(chan struct{})
	runs := 0
	uc := usecase.New(e.deps, usecase.ActionTestWrite,
		usecase.AuditTarget(func(in string, _ receipt) (string, string) { return "row", in }),
		func(ctx context.Context, _ usecase.Call, in string) (receipt, error) {
			runs++
			close(started)
			<-release
			return receipt{Row: in, Run: runs}, e.db.insert(ctx, in)
		})

	type result struct {
		out receipt
		err error
	}
	firstDone := make(chan result)
	go func() {
		out, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
		firstDone <- result{out, err}
	}()
	select {
	case <-started: // the first request now holds the key
	case r := <-firstDone:
		t.Fatalf("first request ended before its body ran: %+v, %v", r.out, r.err)
	}

	_, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
	if !isCode(err, domain.ErrIdempotencyInProgress) {
		t.Errorf("resend during the first request = %v, want %s", err, domain.ErrIdempotencyInProgress.ID())
	}

	close(release)
	first := <-firstDone
	if first.err != nil {
		t.Fatal(first.err)
	}
	later, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
	if err != nil || later != first.out {
		t.Errorf("resend after the first request = %+v, %v; want its result %+v", later, err, first.out)
	}
	if got := e.db.committed(); runs != 1 || !slices.Equal(got.rows, []string{"r1"}) || len(got.audit) != 1 {
		t.Errorf("body runs = %d, rows = %v, audit entries = %d; want one of each", runs, got.rows, len(got.audit))
	}
	assertNoMisuse(t, e.db)
}

// Whatever stops the first attempt, it leaves no data, no saved key, and no
// lock behind, and sending the same key again runs the use case once.
func TestIdempotentCallCanBeRetriedAfterFailure(t *testing.T) {
	boom := errors.New("boom")
	failures := map[string]func(e *env){
		"body fails":           func(e *env) { e.fail = boom },
		"audit write fails":    func(e *env) { e.db.auditErr = boom },
		"saving the key fails": func(e *env) { e.db.saveErr = boom },
		"commit fails":         func(e *env) { e.db.commitErr = boom },
	}
	for name, inject := range failures {
		t.Run(name, func(t *testing.T) {
			e := newEnv()
			uc := e.writer()
			inject(e)

			if _, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1"); !errors.Is(err, boom) {
				t.Fatalf("first attempt = %v, want boom", err)
			}
			if got := e.db.committed(); len(got.rows) != 0 || len(got.audit) != 0 || got.keys != 0 || got.locks != 0 {
				t.Fatalf("after the failed attempt: rows = %v, audit entries = %d, keys = %d, locks = %d; want nothing left",
					got.rows, len(got.audit), got.keys, got.locks)
			}

			e.db.auditErr, e.db.saveErr = nil, nil
			out, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
			if err != nil || out.Row != "r1" {
				t.Fatalf("retry = %+v, %v; want success", out, err)
			}
			if got := e.db.committed(); !slices.Equal(got.rows, []string{"r1"}) || len(got.audit) != 1 || got.keys != 1 {
				t.Errorf("after the retry: rows = %v, audit entries = %d, keys = %d; want one of each", got.rows, len(got.audit), got.keys)
			}
		})
	}
}

// A request that dies mid-way (here: a panic) must not leave the key stuck.
func TestIdempotentKeyIsNotStuckAfterPanic(t *testing.T) {
	e := newEnv()
	crash := true
	uc := usecase.New(e.deps, usecase.ActionTestWrite,
		usecase.AuditTarget(func(in string, _ string) (string, string) { return "row", in }),
		func(ctx context.Context, _ usecase.Call, in string) (string, error) {
			if err := e.db.insert(ctx, in); err != nil {
				return "", err
			}
			if crash {
				panic("process died")
			}
			return in, nil
		})

	func() {
		defer func() { _ = recover() }()
		_, _ = uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
	}()
	if got := e.db.committed(); len(got.rows) != 0 || got.keys != 0 || got.locks != 0 {
		t.Fatalf("after the crash: rows = %v, keys = %d, locks = %d; want nothing left", got.rows, got.keys, got.locks)
	}

	crash = false
	if out, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1"); err != nil || out != "r1" {
		t.Fatalf("retry = %q, %v; want success", out, err)
	}
	if got := e.db.committed(); !slices.Equal(got.rows, []string{"r1"}) || len(got.audit) != 1 {
		t.Errorf("after the retry: rows = %v, audit entries = %d; want one of each", got.rows, len(got.audit))
	}
}

func TestIdempotencyKeyReuseIsRejected(t *testing.T) {
	e := newEnv()
	uc := e.writer()
	other := usecase.New(e.deps, usecase.ActionTestRead, usecase.NoAudit[string, receipt](),
		func(context.Context, usecase.Call, string) (receipt, error) { e.runs++; return receipt{}, nil })
	if _, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1"); err != nil {
		t.Fatal(err)
	}

	if _, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r2"); !isCode(err, domain.ErrIdempotencyKeyReused) {
		t.Errorf("same key, different input = %v, want %s", err, domain.ErrIdempotencyKeyReused.ID())
	}
	if _, err := other.ExecuteIdempotent(context.Background(), admin, "k1", "r1"); !isCode(err, domain.ErrIdempotencyKeyReused) {
		t.Errorf("same key, different use case = %v, want %s", err, domain.ErrIdempotencyKeyReused.ID())
	}
	if got := e.db.committed(); e.runs != 1 || !slices.Equal(got.rows, []string{"r1"}) {
		t.Errorf("body runs = %d, rows = %v; want only the first request to have run", e.runs, got.rows)
	}
}

func TestIdempotencyKeysArePerActor(t *testing.T) {
	e := newEnv()
	uc := e.writer()
	colleague := usecase.Actor{UserID: "u9", Roles: []usecase.Role{usecase.RoleAdmin}}

	for _, actor := range []usecase.Actor{admin, colleague} {
		if _, err := uc.ExecuteIdempotent(context.Background(), actor, "k1", "r-"+actor.UserID); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.db.committed(); e.runs != 2 || len(got.rows) != 2 {
		t.Errorf("body runs = %d, rows = %v; want one run per actor", e.runs, got.rows)
	}
}

func TestIdempotencyKeyMustBeWellFormed(t *testing.T) {
	e := newEnv()
	uc := e.writer()

	for name, key := range map[string]string{"empty": "", "201 characters": strings.Repeat("k", 201)} {
		_, err := uc.ExecuteIdempotent(context.Background(), admin, key, "r1")
		errs := domain.AsErrors(err)
		if len(errs) != 1 || errs[0].Code != domain.ErrInvalidRequest || errs[0].Field != usecase.IdempotencyKeyField {
			t.Errorf("%s key: err = %v, want %s at %s", name, err, domain.ErrInvalidRequest.ID(), usecase.IdempotencyKeyField)
		}
	}
	if got := e.db.committed(); e.runs != 0 || got.txs != 0 {
		t.Errorf("body runs = %d, transactions = %d; want neither for a malformed key", e.runs, got.txs)
	}
	if _, err := uc.ExecuteIdempotent(context.Background(), admin, strings.Repeat("k", 200), "r1"); err != nil {
		t.Errorf("200-character key: %v", err)
	}
}

// The first caller gets the result in its saved form, so it cannot differ
// from what a resend gets, even for fields that JSON does not keep.
func TestIdempotentFirstResultEqualsReplay(t *testing.T) {
	type lossy struct {
		Kept    string
		Dropped string `json:"-"`
	}
	e := newEnv()
	uc := usecase.New(e.deps, usecase.ActionTestWrite,
		usecase.AuditTarget(func(string, lossy) (string, string) { return "row", "1" }),
		func(context.Context, usecase.Call, string) (lossy, error) {
			return lossy{Kept: "kept", Dropped: "only in memory"}, nil
		})

	first, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
	if err != nil {
		t.Fatal(err)
	}
	replay, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", "r1")
	if err != nil {
		t.Fatal(err)
	}
	if first != replay || first != (lossy{Kept: "kept"}) {
		t.Errorf("first = %+v, replay = %+v; want both the saved form", first, replay)
	}
}

func TestExecuteWithoutKeySavesNoKey(t *testing.T) {
	e := newEnv()
	uc := e.writer()

	for range 2 {
		if _, err := uc.Execute(context.Background(), admin, "r1"); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.db.committed(); e.runs != 2 || got.keys != 0 {
		t.Errorf("body runs = %d, keys = %d; want 2 runs and no key", e.runs, got.keys)
	}
}

func TestExecuteIdempotentNeedsAStore(t *testing.T) {
	db := newMemDB()
	deps := usecase.NewDeps(db, db, nil, func() time.Time { return fixedNow })
	ran := false
	uc := usecase.New(deps, usecase.ActionTestRead, usecase.NoAudit[int, int](),
		func(context.Context, usecase.Call, int) (int, error) { ran = true; return 1, nil })

	if _, err := uc.ExecuteIdempotent(context.Background(), admin, "k1", 0); err == nil || ran {
		t.Errorf("err = %v, body ran = %v; want an error and no run without a store", err, ran)
	}
}
