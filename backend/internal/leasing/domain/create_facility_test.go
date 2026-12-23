package domain

import (
	"strings"
	"testing"

	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_001_ValidateNewFacility(t *testing.T) {
	longest := strings.Repeat("床", 20)
	for _, name := range []string{"床", "Wi fi　A", longest} {
		got, err := ValidateNewFacility(Room, " 　"+name+"　 ")
		if err != nil || got != name {
			t.Errorf("trimmed name = %q, %v, want %q", got, err, name)
		}
	}
	for _, tc := range []struct {
		category          Category
		name, field, code string
	}{
		{Room, "", "name", "leasing.facility_name_required"},
		{Public, " 　 ", "name", "leasing.facility_name_required"},
		{Room, "　" + longest + "床 ", "name", "leasing.facility_name_too_long"},
		{Room, "床\x00組", "name", "leasing.facility_name_invalid"},
		{"", "床", "category", "platform.invalid_request"},
		{"other", "床", "category", "platform.invalid_request"},
	} {
		_, err := ValidateNewFacility(tc.category, tc.name)
		errs := platform.AsErrors(err)
		if len(errs) != 1 || errs[0].Field != tc.field || errs[0].Code.ID() != tc.code {
			t.Errorf("(%q, %q): got %v, want %s on %s", tc.category, tc.name, err, tc.code, tc.field)
		}
	}
}
