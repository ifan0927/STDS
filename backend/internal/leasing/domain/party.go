package domain

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	platform "stds/backend/internal/platform/domain"
)

const (
	PartyNameMaxLength  = 50
	PartyPhoneMaxLength = 20
	PartyPhoneLimit     = 5
)

var (
	ErrPartyNotFound               = platform.Define("leasing.party_not_found", platform.KindNotFound, "找不到此客戶")
	ErrPartyInUse                  = platform.Define("leasing.party_in_use", platform.KindConflict, "這位客戶是物業的房東或聯絡人，不能刪除")
	ErrPartyHasLease               = platform.Define("leasing.party_has_lease", platform.KindConflict, "這位客戶有租約，不能刪除")
	ErrPartyTenantPhoneRequired    = platform.Define("leasing.party_tenant_phone_required", platform.KindInvalid, "這位客戶有租約，至少要留一筆電話")
	ErrPartyTenantIdentityRequired = platform.Define("leasing.party_tenant_identity_required", platform.KindInvalid, "這位客戶有租約，不能清除證號")

	ErrPartyNameRequired  = platform.Define("leasing.party_name_required", platform.KindInvalid, "請輸入客戶名稱")
	ErrPartyNameInvalid   = platform.Define("leasing.party_name_invalid", platform.KindInvalid, "客戶名稱含有無法使用的字元")
	ErrPartyNameTooLong   = platform.Define("leasing.party_name_too_long", platform.KindInvalid, "客戶名稱最多 50 個字")
	ErrPartyPhonesTooMany = platform.Define("leasing.party_phones_too_many", platform.KindInvalid, "電話最多 5 筆")
	ErrPartyPhoneInvalid  = platform.Define("leasing.party_phone_invalid", platform.KindInvalid, "電話只能使用數字、- 與 #，並且至少要有一個數字")
	ErrPartyPhoneTooLong  = platform.Define("leasing.party_phone_too_long", platform.KindInvalid, "電話最多 20 個字")

	partyPhone = regexp.MustCompile(`^[#-]*[0-9][0-9#-]*$`)
)

type PartyCategory string

const (
	Person  PartyCategory = "person"
	Company PartyCategory = "company"
)

func (c PartyCategory) Known() bool {
	return c == Person || c == Company
}

func ValidatePartyName(name string) (string, *platform.Error) {
	name = strings.Trim(name, " \u3000")
	switch {
	case name == "":
		return "", platform.AtField(ErrPartyNameRequired, "name")
	case strings.ContainsRune(name, '\x00'):
		return "", platform.AtField(ErrPartyNameInvalid, "name")
	case utf8.RuneCountInString(name) > PartyNameMaxLength:
		return "", platform.AtField(ErrPartyNameTooLong, "name")
	}
	return name, nil
}

// ValidateNewParty validates both creation and full replacement. It preserves
// phone positions and duplicates without changing the input used for idempotency.
func ValidateNewParty(category PartyCategory, name string, phones []string) (string, []string, error) {
	var errs platform.Errors
	if !category.Known() {
		errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "category"))
	}
	name, nameErr := ValidatePartyName(name)
	if nameErr != nil {
		errs = append(errs, nameErr)
	}
	if len(phones) > PartyPhoneLimit {
		errs = append(errs, platform.AtField(ErrPartyPhonesTooMany, "phones"))
	}
	numbers := make([]string, len(phones))
	for i, raw := range phones {
		number := strings.Trim(raw, " \u3000")
		field := "phones[" + strconv.Itoa(i) + "]"
		switch {
		case !partyPhone.MatchString(number):
			errs = append(errs, platform.AtField(ErrPartyPhoneInvalid, field))
		case len(number) > PartyPhoneMaxLength:
			errs = append(errs, platform.AtField(ErrPartyPhoneTooLong, field))
		}
		numbers[i] = number
	}
	return name, numbers, errs.OrNil()
}

type PartyContact struct {
	Phones       []string
	IdentityType string
}

func ValidatePartyContactUpdate(before, after PartyContact, usedByProperty, hasLeases bool) *platform.Error {
	if len(after.Phones) == 0 && usedByProperty {
		return platform.AtField(ErrPartyPhoneRequired, "phones")
	}
	// Existing tenants may be missing either detail. Only reject removals.
	if hasLeases && len(before.Phones) > 0 && len(after.Phones) == 0 {
		return platform.AtField(ErrPartyTenantPhoneRequired, "phones")
	}
	if hasLeases && before.IdentityType != "" && after.IdentityType == "" {
		return platform.AtField(ErrPartyTenantIdentityRequired, "identityType")
	}
	return nil
}

func ValidatePartyDeletion(usedByProperty, hasLeases bool) *platform.Error {
	if usedByProperty {
		return platform.New(ErrPartyInUse)
	}
	if hasLeases {
		return platform.New(ErrPartyHasLease)
	}
	return nil
}
