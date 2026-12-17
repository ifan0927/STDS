package usecase_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/platform/application/usecase"
)

// An exempt operation prepares outside any transaction and does its writes
// in one.
func TestExemptPreparesOutsideAndAppliesInsideOneTransaction(t *testing.T) {
	e := newEnv()
	var prepareInTx, applyInTx bool
	var got usecase.Call
	op := usecase.NewExempt(e.deps, usecase.ActionTestExempt, usecase.NoAudit[string, int](),
		func(ctx context.Context, _ usecase.Call, in string) (string, error) {
			prepareInTx = e.db.inTx(ctx)
			return in + "-prepared", nil
		},
		func(ctx context.Context, c usecase.Call, plan string) (int, error) {
			got, applyInTx = c, e.db.inTx(ctx)
			return len(plan), e.db.insert(ctx, plan)
		})

	out, err := op.Execute(context.Background(), "r1")

	if err != nil || out != len("r1-prepared") {
		t.Fatalf("Execute() = %d, %v; want %d, nil", out, err, len("r1-prepared"))
	}
	if prepareInTx || !applyInTx {
		t.Errorf("prepare in transaction = %v, apply in transaction = %v; want false, true", prepareInTx, applyInTx)
	}
	after := e.db.committed()
	if !slices.Equal(after.rows, []string{"r1-prepared"}) || after.txs != 1 || len(after.audit) != 0 {
		t.Errorf("rows = %v, transactions = %d, audit entries = %d; want [r1-prepared], 1, 0", after.rows, after.txs, len(after.audit))
	}
	if got.Actor.UserID != "" || len(got.Actor.Roles) != 0 || !got.Now.Equal(fixedNow) || got.Now.Location() != time.UTC {
		t.Errorf("Call = %+v, want no actor and now in UTC", got)
	}
	assertNoMisuse(t, e.db)
}

// A system operation is audited by the framework under its declared actor.
func TestExemptSystemOperationIsAuditedAsItsSystemActor(t *testing.T) {
	e := newEnv()
	op := usecase.NewExempt(e.deps, usecase.ActionTestSystem,
		usecase.AuditTarget(func(in string, _ struct{}) (string, string) { return "row", in }),
		usecase.NoPrepare[string],
		func(ctx context.Context, _ usecase.Call, in string) (struct{}, error) {
			return struct{}{}, e.db.insert(ctx, in)
		})

	if _, err := op.Execute(context.Background(), "r1"); err != nil {
		t.Fatal(err)
	}

	got := e.db.committed()
	want := usecase.AuditEntry{OccurredAt: fixedNow.UTC(), ActorID: "system:test", Action: usecase.ActionTestSystem, TargetType: "row", TargetID: "r1"}
	if len(got.audit) != 1 || got.audit[0] != want || !slices.Equal(got.rows, []string{"r1"}) {
		t.Errorf("audit = %+v, rows = %v; want [%+v] and [r1]", got.audit, got.rows, want)
	}
	assertNoMisuse(t, e.db)
}

// Only declared exemptions run, and only when built as declared.
func TestExemptRefusesUndeclaredOrMisbuiltOperation(t *testing.T) {
	target := usecase.AuditTarget(func(string, string) (string, string) { return "row", "1" })
	tests := []struct {
		name   string
		action usecase.Action
		audit  usecase.Audit[string, string]
	}{
		{"use case action", usecase.ActionTestWrite, target},
		{"unknown action", "platform.test.missing", usecase.NoAudit[string, string]()},
		{"audited exemption built with NoAudit", usecase.ActionTestSystem, usecase.NoAudit[string, string]()},
		{"unaudited exemption built with AuditTarget", usecase.ActionTestExempt, target},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			ran := false
			op := usecase.NewExempt(e.deps, tt.action, tt.audit,
				func(_ context.Context, _ usecase.Call, in string) (string, error) { ran = true; return in, nil },
				func(_ context.Context, _ usecase.Call, in string) (string, error) { ran = true; return in, nil })

			if _, err := op.Execute(context.Background(), "r1"); err == nil {
				t.Error("Execute() succeeded, want a refusal")
			}
			if got := e.db.committed(); ran || got.txs != 0 {
				t.Errorf("operation ran = %v, transactions = %d; want neither", ran, got.txs)
			}
		})
	}
}

func TestExemptCommitsNothingOnFailure(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name                           string
		prepareErr, applyErr, auditErr error
		wantTxs                        int
	}{
		{"prepare fails", boom, nil, nil, 0},
		{"apply fails", nil, boom, nil, 1},
		{"audit write fails", nil, nil, boom, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			e.db.auditErr = tt.auditErr
			op := usecase.NewExempt(e.deps, usecase.ActionTestSystem,
				usecase.AuditTarget(func(in string, _ string) (string, string) { return "row", in }),
				func(_ context.Context, _ usecase.Call, in string) (string, error) { return in, tt.prepareErr },
				func(ctx context.Context, _ usecase.Call, in string) (string, error) {
					if err := e.db.insert(ctx, in); err != nil {
						return "", err
					}
					return in, tt.applyErr
				})

			out, err := op.Execute(context.Background(), "r1")

			if !errors.Is(err, boom) || out != "" {
				t.Errorf("Execute() = %q, %v; want nothing and boom", out, err)
			}
			if got := e.db.committed(); len(got.rows) != 0 || len(got.audit) != 0 || got.txs != tt.wantTxs {
				t.Errorf("rows = %v, audit entries = %d, transactions = %d; want nothing committed and %d transactions",
					got.rows, len(got.audit), got.txs, tt.wantTxs)
			}
		})
	}
}

// An operation run inside another's transaction is a savepoint: when it
// fails, its own writes and audit entry are undone, and the outer operation
// may still commit.
func TestExemptNestedFailureIsUndoneWhileOuterCommits(t *testing.T) {
	e := newEnv()
	refused := errors.New("already done")
	inner := usecase.NewExempt(e.deps, usecase.ActionTestSystem,
		usecase.AuditTarget(func(in string, _ struct{}) (string, string) { return "row", in }),
		usecase.NoPrepare[string],
		func(ctx context.Context, _ usecase.Call, in string) (struct{}, error) {
			if err := e.db.insert(ctx, in); err != nil {
				return struct{}{}, err
			}
			if in == "refused" {
				return struct{}{}, refused
			}
			return struct{}{}, nil
		})
	outer := usecase.NewExempt(e.deps, usecase.ActionTestExempt, usecase.NoAudit[string, struct{}](),
		usecase.NoPrepare[string],
		func(ctx context.Context, _ usecase.Call, in string) (struct{}, error) {
			if err := e.db.insert(ctx, "outer"); err != nil {
				return struct{}{}, err
			}
			if _, err := inner.Execute(ctx, in); err != nil && !errors.Is(err, refused) {
				return struct{}{}, err
			}
			return struct{}{}, nil
		})

	if _, err := outer.Execute(context.Background(), "refused"); err != nil {
		t.Fatal(err)
	}
	if got := e.db.committed(); !slices.Equal(got.rows, []string{"outer"}) || len(got.audit) != 0 || got.txs != 1 {
		t.Errorf("rows = %v, audit entries = %d, transactions = %d; want [outer], 0, 1", got.rows, len(got.audit), got.txs)
	}

	if _, err := outer.Execute(context.Background(), "granted"); err != nil {
		t.Fatal(err)
	}
	if got := e.db.committed(); !slices.Equal(got.rows, []string{"outer", "outer", "granted"}) || len(got.audit) != 1 {
		t.Errorf("rows = %v, audit entries = %d; want [outer outer granted] and 1", got.rows, len(got.audit))
	}
	assertNoMisuse(t, e.db)
}

func TestRegisteredListsExemptOperations(t *testing.T) {
	e := newEnv()
	usecase.NewExempt(e.deps, usecase.ActionTestSystem,
		usecase.AuditTarget(func(string, string) (string, string) { return "row", "1" }),
		usecase.NoPrepare[string],
		func(_ context.Context, _ usecase.Call, in string) (string, error) { return in, nil })

	got := e.deps.Registered()
	want := []usecase.ExemptDescriptor{{Action: usecase.ActionTestSystem, Audited: true}}
	if !slices.Equal(got.Exempt, want) || len(got.UseCases) != 0 {
		t.Errorf("registered = %+v, want exempt %+v and no use cases", got, want)
	}
}
