package domain

import "testing"

func TestLEASE_003_PropertyFacilitySelection(t *testing.T) {
	for _, tc := range []struct {
		name              string
		category          Category
		status            Status
		selected, allowed bool
	}{
		{"active public", Public, Active, false, true},
		{"already selected", Public, Active, true, true},
		{"retain inactive", Public, Inactive, true, true},
		{"new inactive", Public, Inactive, false, false},
		{"room equipment", Room, Active, false, false},
		{"missing", "", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePropertyFacility(1, tc.category, tc.status, tc.selected)
			if tc.allowed {
				if err != nil {
					t.Errorf("unexpected rejection: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("accepted unavailable facility")
			}
			wantPropertyValidationError(t, err, "facilityIds[1]",
				"leasing.property_facility_unavailable", "這個設施不能選用，請重新選擇")
		})
	}
}
