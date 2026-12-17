package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

type fakeTx struct{ calls int }

func (f *fakeTx) InTx(ctx context.Context, fn func(context.Context) error) error {
	f.calls++
	return fn(ctx)
}

type fakeAudit struct {
	entries []usecase.AuditEntry
	err     error
}

func (f *fakeAudit) Write(_ context.Context, e usecase.AuditEntry) error {
	if f.err != nil {
		return f.err
	}
	f.entries = append(f.entries, e)
	return nil
}

var fixedNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+8", 8*3600))

func newDeps() (*usecase.Deps, *fakeTx, *fakeAudit) {
	tx, audit := &fakeTx{}, &fakeAudit{}
	return &usecase.Deps{Tx: tx, Audit: audit, Clock: func() time.Time { return fixedNow }}, tx, audit
}

var admin = usecase.Actor{UserID: "u1", Roles: []usecase.Role{usecase.RoleAdmin}}

func TestExecuteRejectsActorWithoutPermission(t *testing.T) {
	deps, tx, _ := newDeps()
	ran := false
	uc := usecase.New(deps, usecase.ActionProfileView, usecase.NoAudit[int, int](),
		func(context.Context, usecase.Call, int) (int, error) { ran = true; return 1, nil })

	_, err := uc.Execute(context.Background(), usecase.Actor{UserID: "u2"}, 0)

	if errs := domain.AsErrors(err); len(errs) != 1 || errs[0].Code != domain.ErrForbidden {
		t.Fatalf("err = %v, want %s", err, domain.ErrForbidden.ID)
	}
	if ran || tx.calls != 0 {
		t.Errorf("body ran=%v, tx calls=%d; want neither", ran, tx.calls)
	}
}

func TestExecuteRunsBodyInTransactionWithUTCNow(t *testing.T) {
	deps, tx, audit := newDeps()
	var got usecase.Call
	uc := usecase.New(deps, usecase.ActionProfileView, usecase.NoAudit[int, int](),
		func(_ context.Context, c usecase.Call, in int) (int, error) { got = c; return in * 2, nil })

	out, err := uc.Execute(context.Background(), admin, 21)

	if err != nil || out != 42 {
		t.Fatalf("Execute() = %d, %v; want 42, nil", out, err)
	}
	if tx.calls != 1 {
		t.Errorf("tx calls = %d, want 1", tx.calls)
	}
	if !got.Now.Equal(fixedNow) || got.Now.Location() != time.UTC {
		t.Errorf("Call.Now = %v, want %v in UTC", got.Now, fixedNow)
	}
	if got.Actor.UserID != "u1" {
		t.Errorf("Call.Actor.UserID = %q, want u1", got.Actor.UserID)
	}
	if len(audit.entries) != 0 {
		t.Errorf("NoAudit use case wrote %d audit entries", len(audit.entries))
	}
}

func TestExecuteWritesAuditEntry(t *testing.T) {
	deps, _, audit := newDeps()
	uc := usecase.New(deps, usecase.ActionProfileView,
		usecase.AuditTarget(func(in string, _ int) (string, string) { return "thing", in }),
		func(context.Context, usecase.Call, string) (int, error) { return 0, nil })

	if _, err := uc.Execute(context.Background(), admin, "t-9"); err != nil {
		t.Fatal(err)
	}

	want := usecase.AuditEntry{OccurredAt: fixedNow.UTC(), ActorID: "u1", Action: usecase.ActionProfileView, TargetType: "thing", TargetID: "t-9"}
	if len(audit.entries) != 1 || audit.entries[0] != want {
		t.Errorf("audit entries = %+v, want [%+v]", audit.entries, want)
	}
}

func TestExecuteSkipsAuditWhenBodyFails(t *testing.T) {
	deps, _, audit := newDeps()
	boom := errors.New("boom")
	uc := usecase.New(deps, usecase.ActionProfileView,
		usecase.AuditTarget(func(int, int) (string, string) { return "thing", "1" }),
		func(context.Context, usecase.Call, int) (int, error) { return 7, boom })

	out, err := uc.Execute(context.Background(), admin, 0)

	if !errors.Is(err, boom) || out != 0 {
		t.Errorf("Execute() = %d, %v; want 0, boom", out, err)
	}
	if len(audit.entries) != 0 {
		t.Errorf("failed use case wrote %d audit entries", len(audit.entries))
	}
}

func TestExecuteFailsWhenAuditFails(t *testing.T) {
	deps, _, audit := newDeps()
	audit.err = errors.New("audit down")
	uc := usecase.New(deps, usecase.ActionProfileView,
		usecase.AuditTarget(func(int, int) (string, string) { return "thing", "1" }),
		func(context.Context, usecase.Call, int) (int, error) { return 7, nil })

	if _, err := uc.Execute(context.Background(), admin, 0); !errors.Is(err, audit.err) {
		t.Errorf("err = %v, want audit error", err)
	}
}

func TestAllowedActions(t *testing.T) {
	if got := usecase.AllowedActions(nil); len(got) != 0 {
		t.Errorf("no roles: got %v, want none", got)
	}
	got := usecase.AllowedActions(admin.Roles)
	if len(got) == 0 || got[0] != usecase.ActionProfileView {
		t.Errorf("admin: got %v, want to include %s", got, usecase.ActionProfileView)
	}
}
