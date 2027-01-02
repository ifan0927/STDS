package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_047_LeaseChangeOutdatedCode(t *testing.T) {
	code := domain.ErrLeaseChangeOutdated
	if code.ID() != "leasing.lease_change_outdated" || code.Kind() != platform.KindConflict ||
		code.Message() != "租約資料已變更，請重新確認變更前後對照" {
		t.Errorf("unexpected stale lease error: %s (kind %v) %q", code.ID(), code.Kind(), code.Message())
	}
}
