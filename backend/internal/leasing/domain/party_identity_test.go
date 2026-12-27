package domain_test

import (
	"strings"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

// Synthetic numbers. I maps to 34; D contributes 3 in an old permit.
// The business ID sums are 15, 15 and 19 (only the last needs the +1).
func TestLEASE_026_IdentityFormats(t *testing.T) {
	for _, tc := range []struct {
		category       domain.PartyCategory
		kind, message  string
		valid, invalid []string
	}{
		{domain.Person, "national_id", "身分證字號不正確，請確認",
			[]string{"A100001231", "I200001235"},
			[]string{"A100001232", "A800001235", "A300001235", "A10000123", "1100001231"}},
		{domain.Person, "resident_permit", "居留證號不正確，請確認",
			[]string{"A800001235", "I900001239", "AA00001239", "ID00001237"},
			[]string{"A800001236", "ID00001238", "A100001231", "AE00001237", "AA0000123"}},
		{domain.Company, "business_id", "統一編號不正確，請確認",
			[]string{"00001237", "00001270", "00001274"},
			[]string{"00001238", "00001271", "00001236", "0001237", "000001237"}},
		{domain.Person, "passport", "護照號碼須為 5 到 20 個英文字母或數字",
			[]string{"TEST1", "ABCDE", "00000", strings.Repeat("Z9", 10)},
			[]string{"TEST", strings.Repeat("9", 21)}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			for _, number := range tc.valid {
				got, err := domain.ValidatePartyIdentity(tc.category, tc.kind, number)
				if err != nil || got != number {
					t.Errorf("%q: got %q, %v", number, got, err)
				}
			}
			// Stripping any inserted character would leave a valid number.
			base := tc.valid[0]
			for _, char := range []string{" ", "　", "-", "－", "\u200b", "é", "Ω", "字"} {
				tc.invalid = append(tc.invalid, base[:3]+char+base[3:])
			}
			for _, number := range tc.invalid {
				_, err := domain.ValidatePartyIdentity(tc.category, tc.kind, number)
				if err == nil || err.Field != "identityNumber" || err.Code.Kind() != platform.KindInvalid ||
					err.Code.ID() != "leasing.party_"+tc.kind+"_invalid" || err.Code.Message() != tc.message {
					t.Errorf("%q: want format error on identityNumber, got %#v", number, err)
				}
			}
		})
	}
}

func TestLEASE_026_NormalizeBeforeValidation(t *testing.T) {
	for _, raw := range []string{"I200001235", " i200001235 ", "　ｉ２００００１２３５　", "\tＩ2０００01235\n"} {
		got, err := domain.ValidatePartyIdentity(domain.Person, "national_id", raw)
		if err != nil || got != "I200001235" {
			t.Errorf("%q: got %q, %v", raw, got, err)
		}
	}
}

func TestLEASE_026_RejectUnknownTypeAndEmptyNumber(t *testing.T) {
	for _, tc := range []struct{ kind, number, field string }{
		{"other", "TEST1", "identityType"},
		{"PASSPORT", "TEST1", "identityType"},
		{"passport", "", "identityNumber"},
		{"passport", " 　 ", "identityNumber"},
	} {
		_, err := domain.ValidatePartyIdentity(domain.Person, tc.kind, tc.number)
		if err == nil || err.Field != tc.field || err.Code.Kind() != platform.KindInvalid {
			t.Errorf("%+v: got %#v", tc, err)
		}
	}
}

func TestLEASE_026_IdentityLetterTable(t *testing.T) {
	check := func(kind, number string) {
		t.Helper()
		got, err := domain.ValidatePartyIdentity(domain.Person, kind, number)
		if err != nil || got != number {
			t.Errorf("%q: got %q, %v", number, got, err)
		}
	}
	for i, digit := range "12345678390012434567891902" {
		check("national_id", string('A'+rune(i))+"10000000"+string(digit))
	}
	check("resident_permit", "AB00000001")
	check("resident_permit", "AC00000003")
}
