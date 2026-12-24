package usecase_test

import (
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
