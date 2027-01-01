package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_049_ValidateLeaseVoid(t *testing.T) {
	_, err := domain.ValidateLeaseVoid(true, "")
	if err == nil || err.Code.ID() != "leasing.lease_has_rent_receipts" || err.Code.Kind() != platform.KindConflict || err.Field != "" {
		t.Errorf("expected rent conflict before reason validation, got %v", err)
	}
	if _, err := domain.ValidateLeaseVoid(false, "　"); err == nil || err.Code != domain.ErrVoidReasonRequired || err.Field != "reason" {
		t.Errorf("expected required reason without rent receipts, got %v", err)
	}
	if reason, err := domain.ValidateLeaseVoid(false, "　誤建 "); err != nil || reason != "誤建" {
		t.Errorf("reason = %q, %v, want trimmed reason", reason, err)
	}
}
