package domain

import (
	"regexp"
	"strings"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrPartyIdentityNotFound      = platform.Define("leasing.party_identity_not_found", platform.KindNotFound, "此客戶尚未填寫證號")
	ErrPartyNationalIDInvalid     = platform.Define("leasing.party_national_id_invalid", platform.KindInvalid, "身分證字號不正確，請確認")
	ErrPartyResidentPermitInvalid = platform.Define("leasing.party_resident_permit_invalid", platform.KindInvalid, "居留證號不正確，請確認")
	ErrPartyBusinessIDInvalid     = platform.Define("leasing.party_business_id_invalid", platform.KindInvalid, "統一編號不正確，請確認")
	ErrPartyPassportInvalid       = platform.Define("leasing.party_passport_invalid", platform.KindInvalid, "護照號碼須為 5 到 20 個英文字母或數字")
	ErrPartyIdentityTypeMismatch  = platform.Define("leasing.party_identity_type_mismatch", platform.KindInvalid, "證號類別與客戶類別不符")
	ErrPartyIdentityRequired      = platform.Define("leasing.party_identity_required", platform.KindInvalid, "請填寫證號")
	ErrPartyIdentityTaken         = platform.Define("leasing.party_identity_taken", platform.KindConflict, "此證號已有客戶")
)

var partyIdentityRules = map[string]struct {
	category PartyCategory
	format   *regexp.Regexp
	checksum func(string) bool
	invalid  platform.Code
}{
	"national_id":     {Person, regexp.MustCompile(`^[A-Z][12][0-9]{8}$`), personalIDChecksum, ErrPartyNationalIDInvalid},
	"resident_permit": {Person, regexp.MustCompile(`^[A-Z][89A-D][0-9]{8}$`), personalIDChecksum, ErrPartyResidentPermitInvalid},
	"business_id":     {Company, regexp.MustCompile(`^[0-9]{8}$`), businessIDChecksum, ErrPartyBusinessIDInvalid},
	"passport":        {Person, regexp.MustCompile(`^[A-Z0-9]{5,20}$`), nil, ErrPartyPassportInvalid},
}

// ValidatePartyIdentityType also checks the retained type when a party changes category.
func ValidatePartyIdentityType(category PartyCategory, kind string) *platform.Error {
	rule, ok := partyIdentityRules[kind]
	if !ok {
		return platform.AtField(platform.ErrInvalidRequest, "identityType")
	}
	if category != rule.category {
		return platform.AtField(ErrPartyIdentityTypeMismatch, "identityType")
	}
	return nil
}

// ValidatePartyIdentityUpdate returns a normalized replacement, or an empty
// number to clear an omitted type or retain an unchanged type.
func ValidatePartyIdentityUpdate(category PartyCategory, storedKind, kind, raw string) (string, *platform.Error) {
	if PartyIdentityBlank(raw) {
		if kind == "" {
			return "", nil
		}
		if kind == storedKind {
			return "", ValidatePartyIdentityType(category, kind)
		}
	}
	return ValidatePartyIdentity(category, kind, raw)
}

// ValidatePartyIdentity returns the normalized number for a selected identity type.
func ValidatePartyIdentity(category PartyCategory, kind, raw string) (string, *platform.Error) {
	if err := ValidatePartyIdentityType(category, kind); err != nil {
		return "", err
	}
	rule := partyIdentityRules[kind]
	number := normalizePartyIdentity(raw)
	if number == "" {
		return "", platform.AtField(ErrPartyIdentityRequired, "identityNumber")
	}
	if !rule.format.MatchString(number) || (rule.checksum != nil && !rule.checksum(number)) {
		return "", platform.AtField(rule.invalid, "identityNumber")
	}
	return number, nil
}

// PartyIdentityDisplay takes a validated, normalized ASCII number.
func PartyIdentityDisplay(kind, number string) string {
	if kind == "business_id" {
		return number
	}
	prefix := 3
	if kind == "passport" && len(number) < 8 {
		prefix = 0
	}
	return number[:prefix] + strings.Repeat("*", len(number)-prefix-2) + number[len(number)-2:]
}

// PartyIdentityBlank reports whether normalization leaves no number.
func PartyIdentityBlank(raw string) bool {
	return normalizePartyIdentity(raw) == ""
}

func normalizePartyIdentity(raw string) string {
	folded := strings.Map(func(r rune) rune {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			return r - 0xFEE0
		case r == 0x3000:
			return ' '
		}
		return r
	}, raw)
	// Unicode uppercasing could turn other letters (e.g. dotless i) into ASCII.
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}, strings.TrimSpace(folded))
}

// The format check guarantees ten ASCII characters. Old permits use the
// units digit of the second letter's code in place of the second digit.
func personalIDChecksum(number string) bool {
	codes := [...]int{
		10, 11, 12, 13, 14, 15, 16, 17, 34, 18, 19, 20, 21,
		22, 35, 23, 24, 25, 26, 27, 28, 29, 32, 30, 31, 33,
	}
	first := codes[number[0]-'A']
	sum := first/10 + first%10*9
	for i := 1; i <= 8; i++ {
		digit := int(number[i] - '0')
		if number[i] >= 'A' {
			digit = codes[number[i]-'A'] % 10
		}
		sum += digit * (9 - i)
	}
	return (sum+int(number[9]-'0'))%10 == 0
}

func businessIDChecksum(number string) bool {
	sum := 0
	for i, weight := range [...]int{1, 2, 1, 2, 1, 2, 4, 1} {
		product := int(number[i]-'0') * weight
		sum += product/10 + product%10
	}
	return sum%5 == 0 || (number[6] == '7' && (sum+1)%5 == 0)
}
