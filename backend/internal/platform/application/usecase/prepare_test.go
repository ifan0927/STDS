package usecase_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

func TestPrepareAfterAuthorizationBeforeHash(t *testing.T) {
	e := newEnv()
	prepareErr := errors.New("prepare failed")
	prepared := 0
	uc := usecase.New(e.deps, usecase.ActionTestRead, usecase.NoAudit[string, string](),
		func(_ context.Context, _ usecase.Call, in string) (string, error) {
			e.runs++
			return in, nil
		}, func(in string) (string, error) {
			prepared++
			if in == "fail" {
				return "", prepareErr
			}
			return "prepared", nil
		})

	if _, err := uc.ExecuteIdempotent(t.Context(), nobody, "key", "raw"); !isCode(err, domain.ErrForbidden) || prepared != 0 {
		t.Fatalf("unauthorized: err = %v, preparations = %d", err, prepared)
	}
	if _, err := uc.ExecuteIdempotent(t.Context(), admin, "key", "fail"); !errors.Is(err, prepareErr) || e.runs != 0 || e.db.committed().txs != 0 {
		t.Fatalf("prepare failure: err = %v, runs = %d, want no transaction or body", err, e.runs)
	}
	out, err := uc.ExecuteIdempotent(t.Context(), admin, "key", "raw")
	if err != nil || out != "prepared" || e.runs != 1 {
		t.Fatalf("out = %q, err = %v, runs = %d", out, err, e.runs)
	}
	want := sha256.Sum256([]byte(string(usecase.ActionTestRead) + "\n" + `"prepared"`))
	if e.db.keys[admin.UserID+"/key"].RequestHash != hex.EncodeToString(want[:]) {
		t.Error("request hash does not match the prepared input")
	}
}
