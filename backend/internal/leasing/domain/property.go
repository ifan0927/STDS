package domain

import (
	"strings"
	"unicode/utf8"

	platform "stds/backend/internal/platform/domain"
)

const (
	PropertyNameMaxLength    = 50
	PropertyAddressMaxLength = 100
)

var (
	ErrPropertyNameRequired    = platform.Define("leasing.property_name_required", platform.KindInvalid, "請輸入物業名稱")
	ErrPropertyNameInvalid     = platform.Define("leasing.property_name_invalid", platform.KindInvalid, "物業名稱含有無法使用的字元")
	ErrPropertyNameTooLong     = platform.Define("leasing.property_name_too_long", platform.KindInvalid, "物業名稱最多 50 個字")
	ErrPropertyNameTaken       = platform.Define("leasing.property_name_taken", platform.KindConflict, "已有其他物業使用這個名稱或簡稱")
	ErrPropertyAddressRequired = platform.Define("leasing.property_address_required", platform.KindInvalid, "請輸入物業地址")
	ErrPropertyAddressInvalid  = platform.Define("leasing.property_address_invalid", platform.KindInvalid, "物業地址含有無法使用的字元")
	ErrPropertyAddressTooLong  = platform.Define("leasing.property_address_too_long", platform.KindInvalid, "物業地址最多 100 個字")
	ErrPropertyPartyUnknown    = platform.Define("leasing.property_party_unknown", platform.KindInvalid, "找不到這位客戶，請重新選擇")
)

type PropertyStatus string

const (
	Managed PropertyStatus = "managed"
	Ended   PropertyStatus = "ended"
)

func (s PropertyStatus) Known() bool {
	return s == Managed || s == Ended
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
