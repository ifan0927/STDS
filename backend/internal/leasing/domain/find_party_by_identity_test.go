package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_026_FindPartyIdentityValidation(t *testing.T) {
	for _, tc := range []struct {
		category                       domain.PartyCategory
		kind, raw, normalized, invalid string
		code                           platform.Code
	}{
		{domain.Person, "national_id", "　ａ１００００１２３１ ", "A100001231", "ａ１００００１２３２", domain.ErrPartyNationalIDInvalid},
		{domain.Person, "resident_permit", " ｉｄ００００１２３７　", "ID00001237", "ｉｄ００００１２３８", domain.ErrPartyResidentPermitInvalid},
		{domain.Company, "business_id", " ００００１２７４　", "00001274", "００００１２７１", domain.ErrPartyBusinessIDInvalid},
		{domain.Person, "passport", "　ｔｅｓｔ４２ ", "TEST42", "ｔｅｓｔ　４２", domain.ErrPartyPassportInvalid},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			got, err := domain.ValidatePartyIdentity(tc.category, tc.kind, tc.raw)
			if err != nil || got != tc.normalized {
				t.Errorf("wrong normalized identity or unexpected error: %v", err)
			}
			_, err = domain.ValidatePartyIdentity(tc.category, tc.kind, tc.invalid)
			if err == nil || err.Code != tc.code || err.Field != "identityNumber" {
				t.Errorf("want %s on identityNumber, got %v", tc.code.ID(), err)
			}
		})
	}
}
