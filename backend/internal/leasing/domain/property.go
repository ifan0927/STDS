package domain

import (
	"slices"
	"strings"
	"unicode/utf8"

	platform "stds/backend/internal/platform/domain"
)

const (
	PropertyNameMaxLength      = 50
	PropertyAddressMaxLength   = 100
	PropertyShortNameMaxLength = 10
	PropertyNoteMaxLength      = 2000
)

var (
	ErrPropertyNotFound         = platform.Define("leasing.property_not_found", platform.KindNotFound, "找不到此物業")
	ErrPropertyInUse            = platform.Define("leasing.property_in_use", platform.KindConflict, "這個物業還有房間，不能刪除")
	ErrPropertyState            = platform.Define("leasing.property_state", platform.KindConflict, "物業目前的狀態不允許此操作")
	ErrPropertyNameRequired     = platform.Define("leasing.property_name_required", platform.KindInvalid, "請輸入物業名稱")
	ErrPropertyNameInvalid      = platform.Define("leasing.property_name_invalid", platform.KindInvalid, "物業名稱含有無法使用的字元")
	ErrPropertyNameTooLong      = platform.Define("leasing.property_name_too_long", platform.KindInvalid, "物業名稱最多 50 個字")
	ErrPropertyNameTaken        = platform.Define("leasing.property_name_taken", platform.KindConflict, "已有其他物業使用這個名稱或簡稱")
	ErrPropertyAddressRequired  = platform.Define("leasing.property_address_required", platform.KindInvalid, "請輸入物業地址")
	ErrPropertyAddressInvalid   = platform.Define("leasing.property_address_invalid", platform.KindInvalid, "物業地址含有無法使用的字元")
	ErrPropertyAddressTooLong   = platform.Define("leasing.property_address_too_long", platform.KindInvalid, "物業地址最多 100 個字")
	ErrPropertyPartyUnknown     = platform.Define("leasing.property_party_unknown", platform.KindInvalid, "找不到這位客戶，請重新選擇")
	ErrPropertyShortNameInvalid = platform.Define("leasing.property_short_name_invalid", platform.KindInvalid, "物業簡稱含有無法使用的字元")
	ErrPropertyShortNameTooLong = platform.Define("leasing.property_short_name_too_long", platform.KindInvalid, "物業簡稱最多 10 個字")
	ErrPropertyNoteInvalid      = platform.Define("leasing.property_note_invalid", platform.KindInvalid, "備註含有無法使用的字元")
	ErrPropertyNoteTooLong      = platform.Define("leasing.property_note_too_long", platform.KindInvalid, "備註最多 2,000 個字")
)

type PropertyStatus string

const (
	Managed PropertyStatus = "managed"
	Ended   PropertyStatus = "ended"
)

var propertyTransitions = map[PropertyStatus][]PropertyStatus{
	Managed: {Ended},
	Ended:   {Managed},
}

func (s PropertyStatus) Known() bool {
	_, ok := propertyTransitions[s]
	return ok
}

func (s PropertyStatus) CanTransitionTo(next PropertyStatus) bool {
	return slices.Contains(propertyTransitions[s], next)
}

func ValidateNewProperty(name, address string) (string, string, error) {
	var errs platform.Errors
	name = strings.Trim(name, " \u3000")
	switch {
	case name == "":
		errs = append(errs, platform.AtField(ErrPropertyNameRequired, "name"))
	case strings.ContainsRune(name, '\x00'):
		errs = append(errs, platform.AtField(ErrPropertyNameInvalid, "name"))
	case utf8.RuneCountInString(name) > PropertyNameMaxLength:
		errs = append(errs, platform.AtField(ErrPropertyNameTooLong, "name"))
	}

	address = strings.Trim(address, " \u3000")
	switch {
	case address == "":
		errs = append(errs, platform.AtField(ErrPropertyAddressRequired, "address"))
	case strings.ContainsRune(address, '\x00'):
		errs = append(errs, platform.AtField(ErrPropertyAddressInvalid, "address"))
	case utf8.RuneCountInString(address) > PropertyAddressMaxLength:
		errs = append(errs, platform.AtField(ErrPropertyAddressTooLong, "address"))
	}
	return name, address, errs.OrNil()
}

func ValidatePropertyShortName(raw string) (string, *platform.Error) {
	name := strings.Trim(raw, " \u3000")
	switch {
	case strings.ContainsRune(name, '\x00'):
		return "", platform.AtField(ErrPropertyShortNameInvalid, "shortName")
	case utf8.RuneCountInString(name) > PropertyShortNameMaxLength:
		return "", platform.AtField(ErrPropertyShortNameTooLong, "shortName")
	}
	return name, nil
}

func ValidatePropertyNote(field, raw string) (string, *platform.Error) {
	switch {
	case strings.TrimSpace(raw) == "":
		return "", nil
	case strings.ContainsRune(raw, '\x00'):
		return "", platform.AtField(ErrPropertyNoteInvalid, field)
	case utf8.RuneCountInString(raw) > PropertyNoteMaxLength:
		return "", platform.AtField(ErrPropertyNoteTooLong, field)
	}
	return raw, nil
}
