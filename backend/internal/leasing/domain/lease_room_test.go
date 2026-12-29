package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_014_ValidateLeaseRoom(t *testing.T) {
	for _, tc := range []struct {
		name          string
		property      domain.PropertyStatus
		room          domain.RoomStatus
		code, message string
	}{
		{"LEASE-014 ended property", domain.Ended, domain.Rentable, "leasing.lease_property_ended", "此物業已結束代管，不能新增租約"},
		{"LEASE-014 property takes precedence", domain.Ended, domain.RoomInactive, "leasing.lease_property_ended", "此物業已結束代管，不能新增租約"},
		{"LEASE-024 inactive room", domain.Managed, domain.RoomInactive, "leasing.lease_room_inactive", "此房間已停用，不能新增租約"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateLeaseRoom(tc.property, tc.room)
			if err == nil || err.Code.Kind() != platform.KindConflict || err.Field != "roomId" ||
				err.Code.ID() != tc.code || err.Code.Message() != tc.message {
				t.Errorf("got %v, want conflict %s on roomId (%s)", err, tc.code, tc.message)
			}
		})
	}
}

func TestLEASE_024_ManagedRentableRoomAllowsLease(t *testing.T) {
	if err := domain.ValidateLeaseRoom(domain.Managed, domain.Rentable); err != nil {
		t.Errorf("rentable room under management: %v", err)
	}
}
