package domain

import (
	"strings"
	"testing"

	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_008_NewPropertyName(t *testing.T) {
	longest := "RiVer　" + strings.Repeat("樓", 44)
	name, _, err := ValidateNewProperty(" 　"+longest+"　 ", "一號")
	if err != nil || name != longest {
		t.Errorf("name = %q, %v, want %q", name, err, longest)
	}
	for _, tc := range []struct{ input, code, message string }{
		{"", "leasing.property_name_required", "請輸入物業名稱"},
		{" 　 ", "leasing.property_name_required", "請輸入物業名稱"},
		{"甲\x00乙", "leasing.property_name_invalid", "物業名稱含有無法使用的字元"},
		{"　" + longest + "甲 ", "leasing.property_name_too_long", "物業名稱最多 50 個字"},
	} {
		_, _, err := ValidateNewProperty(tc.input, "一號")
		wantPropertyValidationError(t, err, "name", tc.code, tc.message)
	}
}

func TestLEASE_010_NewPropertyAddress(t *testing.T) {
	longest := "中山 路" + strings.Repeat("址", 96)
	_, address, err := ValidateNewProperty("河岸", " 　"+longest+"　 ")
	if err != nil || address != longest {
		t.Errorf("address = %q, %v, want %q", address, err, longest)
	}
	for _, tc := range []struct{ input, code, message string }{
		{"", "leasing.property_address_required", "請輸入物業地址"},
		{" 　 ", "leasing.property_address_required", "請輸入物業地址"},
		{"路\x00號", "leasing.property_address_invalid", "物業地址含有無法使用的字元"},
		{"　" + longest + "甲 ", "leasing.property_address_too_long", "物業地址最多 100 個字"},
	} {
		_, _, err := ValidateNewProperty("河岸", tc.input)
		wantPropertyValidationError(t, err, "address", tc.code, tc.message)
	}
}

func wantPropertyValidationError(t *testing.T, err error, field, code, message string) {
	t.Helper()
	errs := platform.AsErrors(err)
	if len(errs) != 1 || errs[0].Field != field || errs[0].Code.ID() != code ||
		errs[0].Code.Kind() != platform.KindInvalid || errs[0].Code.Message() != message {
		t.Errorf("got %v, want %s on %s (%s)", err, code, field, message)
	}
}
