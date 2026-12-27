package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_027_PartyIdentityNotFoundCode(t *testing.T) {
	code := domain.ErrPartyIdentityNotFound
	if code.ID() != "leasing.party_identity_not_found" || code.Kind() != platform.KindNotFound || code.Message() != "此客戶尚未填寫證號" {
		t.Errorf("missing identity = %s (kind %v) %q", code.ID(), code.Kind(), code.Message())
	}
}
