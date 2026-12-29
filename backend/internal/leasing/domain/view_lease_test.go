package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_031_LeaseNotFoundCode(t *testing.T) {
	err := domain.ErrLeaseNotFound
	if err.ID() != "leasing.lease_not_found" || err.Kind() != platform.KindNotFound || err.Message() != "找不到此租約" {
		t.Errorf("missing lease = %s (kind %v) %q", err.ID(), err.Kind(), err.Message())
	}
}
