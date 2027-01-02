package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_049_LeaseAlreadyVoidedCode(t *testing.T) {
	err := domain.ErrLeaseAlreadyVoided
	if err.ID() != "leasing.lease_already_voided" || err.Kind() != platform.KindConflict || err.Message() != "此租約已作廢" {
		t.Errorf("voided lease = %s (kind %v) %q", err.ID(), err.Kind(), err.Message())
	}
}

func TestLEASE_037_VoidedStatus(t *testing.T) {
	if domain.LeaseVoided != "voided" {
		t.Errorf("voided lease status = %q, want voided", domain.LeaseVoided)
	}
}
