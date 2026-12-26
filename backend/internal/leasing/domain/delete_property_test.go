package domain

import (
	"testing"

	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_015_PropertyInUseCode(t *testing.T) {
	if ErrPropertyInUse.ID() != "leasing.property_in_use" || ErrPropertyInUse.Kind() != platform.KindConflict {
		t.Errorf("property in use = %s (kind %v), want leasing.property_in_use (conflict)", ErrPropertyInUse.ID(), ErrPropertyInUse.Kind())
	}
	const want = "這個物業還有房間，不能刪除"
	if got := ErrPropertyInUse.Message(); got != want {
		t.Errorf("property in use message = %q, want %q", got, want)
	}
}
