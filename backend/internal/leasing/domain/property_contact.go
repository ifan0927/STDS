package domain

import platform "stds/backend/internal/platform/domain"

var (
	ErrPropertyPartyPhoneRequired = platform.Define("leasing.property_party_phone_required", platform.KindInvalid, "房東與聯絡人至少要有一筆電話")
	ErrPartyPhoneRequired         = platform.Define("leasing.party_phone_required", platform.KindInvalid, "這位客戶是物業的房東或聯絡人，至少要留一筆電話")
)

func SeparateContactID(landlordID, contactID string) string {
	if contactID == landlordID {
		return ""
	}
	return contactID
}

func ValidatePropertyParty(field string, found bool, phones []string) *platform.Error {
	if !found {
		return platform.AtField(ErrPropertyPartyUnknown, field)
	}
	if len(phones) == 0 {
		return platform.AtField(ErrPropertyPartyPhoneRequired, field)
	}
	return nil
}
