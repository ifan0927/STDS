package domain

import (
	"testing"

	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_007_PartyInUseCode(t *testing.T) {
	if ErrPartyInUse.ID() != "leasing.party_in_use" || ErrPartyInUse.Kind() != platform.KindConflict {
		t.Errorf("party in use = %s (kind %v), want leasing.party_in_use (conflict)", ErrPartyInUse.ID(), ErrPartyInUse.Kind())
	}
	const want = "這位客戶是物業的房東或聯絡人，不能刪除"
	if got := ErrPartyInUse.Message(); got != want {
		t.Errorf("party in use message = %q, want %q", got, want)
	}
}
