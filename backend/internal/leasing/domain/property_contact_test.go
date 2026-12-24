package domain

import "testing"

func TestLEASE_012_SeparateContactID(t *testing.T) {
	for contact, want := range map[string]string{"": "", "a": "", "b": "b"} {
		if got := SeparateContactID("a", contact); got != want {
			t.Errorf("landlord a, contact %q: got %q, want %q", contact, got, want)
		}
	}
}

func TestLEASE_006_PropertyPartyPhones(t *testing.T) {
	for _, field := range []string{"landlordId", "contactId"} {
		wantPropertyValidationError(t, ValidatePropertyParty(field, false, nil),
			field, "leasing.property_party_unknown", "找不到這位客戶，請重新選擇")
		wantPropertyValidationError(t, ValidatePropertyParty(field, true, []string{}),
			field, "leasing.property_party_phone_required", "房東與聯絡人至少要有一筆電話")
		if err := ValidatePropertyParty(field, true, []string{"9"}); err != nil {
			t.Errorf("%s with one phone: %v", field, err)
		}
	}
}
