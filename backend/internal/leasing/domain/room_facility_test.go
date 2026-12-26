package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
)

func TestLEASE_003_RoomFacilitySelection(t *testing.T) {
	for _, tc := range []struct {
		name              string
		category          domain.Category
		status            domain.Status
		selected, allowed bool
	}{
		{"LEASE-003 active", domain.Room, domain.Active, false, true},
		{"LEASE-003 retain active", domain.Room, domain.Active, true, true},
		{"LEASE-003 retain inactive", domain.Room, domain.Inactive, true, true},
		{"LEASE-003 new inactive", domain.Room, domain.Inactive, false, false},
		{"LEASE-003 missing", "", "", false, false},
		{"LEASE-003 public", domain.Public, domain.Active, false, false},
		{"LEASE-003 selected public", domain.Public, domain.Inactive, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateRoomFacility(2, tc.category, tc.status, tc.selected)
			if tc.allowed {
				if err != nil {
					t.Errorf("unexpected rejection: %v", err)
				}
				return
			}
			wantRoomFieldError(t, err, "facilityIds[2]",
				"leasing.room_facility_unavailable", "這個設備不能選用，請重新選擇")
		})
	}
}
