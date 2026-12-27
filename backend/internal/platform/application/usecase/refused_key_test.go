package usecase_test

import (
	"testing"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

func TestFailedRefusalLeavesKeyAvailable(t *testing.T) {
	for _, stage := range []string{"save", "commit"} {
		t.Run(stage, func(t *testing.T) {
			e := newEnv()
			uc := e.writer()
			e.fail = domain.New(domain.ErrInvalidRequest)
			// Even a domain-shaped storage error is a system failure here.
			failure := domain.New(domain.ErrUserEmailTaken)
			if stage == "save" {
				e.db.saveErr = failure
			} else {
				e.db.commitErr = failure
			}
			_, err := uc.ExecuteIdempotent(t.Context(), admin, "key", "row")
			if !isCode(err, domain.ErrInternal) || usecase.OperationRefused(err) {
				t.Fatalf("got %v, want unmarked internal error", err)
			}
			got := e.db.committed()
			if got.keys != 0 || got.locks != 0 || len(got.rows) != 0 || len(got.audit) != 0 {
				t.Fatalf("failed refusal left %+v", got)
			}
			e.db.saveErr = nil
			out, err := uc.ExecuteIdempotent(t.Context(), admin, "key", "row")
			if err != nil || out.Run != 2 || out.Row != "row" {
				t.Fatalf("retry = %+v, %v, want a successful second run", out, err)
			}
		})
	}
}
