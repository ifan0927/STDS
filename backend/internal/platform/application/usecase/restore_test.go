package usecase_test

import (
	"context"
	"testing"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

func TestRestoreFieldsOnlyAfterSuccessfulExecutionOrReplay(t *testing.T) {
	e := newEnv()
	restored := 0
	uc := usecase.New(e.deps, usecase.ActionTestRead, usecase.NoAudit[string, string](),
		func(context.Context, usecase.Call, string) (string, error) {
			e.runs++
			return "saved", nil
		}, func(in string) (string, error) { return "prepared-" + in, nil },
	).WithRestoredFields(func(in, out string) string {
		restored++
		return out + "/" + in
	})

	for range 2 {
		out, err := uc.ExecuteIdempotent(t.Context(), admin, "key", "input")
		if err != nil || out != "saved/prepared-input" {
			t.Fatalf("got %q, %v", out, err)
		}
	}
	if got := string(e.db.keys[admin.UserID+"/key"].Result); got != `"saved"` {
		t.Errorf("saved result includes restored fields: %s", got)
	}
	if _, err := uc.ExecuteIdempotent(t.Context(), admin, "key", "other"); !isCode(err, domain.ErrIdempotencyKeyReused) {
		t.Fatalf("mismatched input: %v", err)
	}
	if restored != 2 || e.runs != 1 {
		t.Errorf("restored %d times, ran %d times", restored, e.runs)
	}
}
