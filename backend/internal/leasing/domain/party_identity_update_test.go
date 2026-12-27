package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
)

func TestLEASE_026_BlankNumberOnIdentityUpdate(t *testing.T) {
	for _, stored := range []string{"", "national_id"} {
		_, err := domain.ValidatePartyIdentityUpdate(domain.Person, stored, "passport", " 　 ")
		if err == nil || err.Code != domain.ErrPartyIdentityRequired || err.Field != "identityNumber" {
			t.Errorf("stored type %q: want a required number, got %v", stored, err)
		}
	}
	number, err := domain.ValidatePartyIdentityUpdate(domain.Person, "passport", "passport", " 　 ")
	if number != "" || err != nil {
		t.Errorf("expected to keep the passport, got %q, %v", number, err)
	}
}
