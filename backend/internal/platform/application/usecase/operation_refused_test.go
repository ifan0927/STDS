package usecase_test

import (
	"context"
	"slices"
	"testing"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

func TestOperationRefusedRollsBackWrites(t *testing.T) {
	e := newEnv()
	uc := e.writer()
	e.fail = domain.New(domain.ErrInvalidRequest)
	_, err := uc.ExecuteIdempotent(t.Context(), admin, "key", "row")
	if !isCode(err, domain.ErrInvalidRequest) || !usecase.OperationRefused(err) {
		t.Fatalf("body failure = %v, want marked invalid request", err)
	}
	got := e.db.committed()
	if e.runs != 1 || len(got.rows) != 0 || len(got.audit) != 0 || got.keys != 0 || got.locks != 0 {
		t.Fatalf("body runs = %d, committed = %+v, want one run and no changes", e.runs, got)
	}
	_, err = uc.ExecuteIdempotent(t.Context(), admin, "", "row")
	if !isCode(err, domain.ErrInvalidRequest) || usecase.OperationRefused(err) || e.runs != 1 {
		t.Fatalf("invalid key = %v, runs = %d, want unmarked invalid request before the body", err, e.runs)
	}
}

func TestExecuteStripsInnerOperationRefusal(t *testing.T) {
	e := newEnv()
	inner := e.writer()
	fields := domain.Errors{
		domain.AtField(domain.ErrUserEmailInvalid, "email"),
		domain.AtField(domain.ErrUserNameRequired, "displayName"),
	}
	e.fail = fields
	outer := usecase.New(e.deps, usecase.ActionTestRead, usecase.NoAudit[string, receipt](),
		func(ctx context.Context, call usecase.Call, in string) (receipt, error) {
			out, err := inner.ExecuteIdempotent(ctx, call.Actor, "inner", in)
			if !usecase.OperationRefused(err) {
				t.Fatalf("inner refusal missing marker: %v", err)
			}
			return out, err
		})

	_, err := outer.Execute(t.Context(), admin, "row")
	if usecase.OperationRefused(err) {
		t.Error("unkeyed Execute propagated the inner operationRefused marker")
	}
	if !slices.Equal(domain.AsErrors(err), fields) || err.Error() != fields.Error() {
		t.Errorf("outer error = %v, want original field errors %v", err, fields)
	}
}

func TestNonBodyErrorsStripOperationRefusal(t *testing.T) {
	e := newEnv()
	uc := e.writer()
	original := domain.New(domain.ErrInvalidRequest)
	e.fail = original
	_, marked := uc.ExecuteIdempotent(t.Context(), admin, "inner", "row")
	if !usecase.OperationRefused(marked) {
		t.Fatalf("expected a marked error, got %v", marked)
	}

	e.db.auditErr = marked
	_, err := uc.ExecuteIdempotent(t.Context(), admin, "outer", "row")
	if err != original || usecase.OperationRefused(err) {
		t.Errorf("audit error = %v, want original unmarked error", err)
	}

	exempt := usecase.NewExempt(e.deps, usecase.ActionTestExempt, usecase.NoAudit[string, string](),
		usecase.NoPrepare[string], func(context.Context, usecase.Call, string) (string, error) {
			return "", marked
		})
	if _, err := exempt.Execute(t.Context(), "row"); err != original || usecase.OperationRefused(err) {
		t.Errorf("exempt error = %v, want original unmarked error", err)
	}
}
