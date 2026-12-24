package domain

import (
	"testing"

	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_004_PartyNotFoundCode(t *testing.T) {
	if ErrPartyNotFound.ID() != "leasing.party_not_found" || ErrPartyNotFound.Kind() != platform.KindNotFound {
		t.Errorf("missing party = %s (kind %v), want leasing.party_not_found (not found)", ErrPartyNotFound.ID(), ErrPartyNotFound.Kind())
	}
}
