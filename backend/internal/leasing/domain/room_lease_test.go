package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func wantRoomConflict(t *testing.T, err error, code, message string) {
	t.Helper()
	got := platform.AsErrors(err)
	if len(got) != 1 || got[0].Field != "" || got[0].Code.Kind() != platform.KindConflict ||
		got[0].Code.ID() != code || got[0].Code.Message() != message {
		t.Errorf("got %+v, want conflict %s (%s) without a field", got, code, message)
	}
}

func TestLEASE_025_RoomDeletionWithLeases(t *testing.T) {
	wantRoomConflict(t, domain.ValidateRoomDeletion(true), "leasing.room_in_use", "此房間有租約，不能刪除")
	if err := domain.ValidateRoomDeletion(false); err != nil {
		t.Errorf("delete without leases: %v", err)
	}
}

func TestLEASE_024_RoomTransitionsWithLeases(t *testing.T) {
	for _, tc := range []struct {
		name          string
		from, next    domain.RoomStatus
		hasLeases     bool
		code, message string
	}{
		{"LEASE-024 leased", domain.Rentable, domain.RoomInactive, true, "leasing.room_leased", "此房間有租約，不能停用"},
		{"LEASE-024 already inactive", domain.RoomInactive, domain.RoomInactive, true, "leasing.room_state", "房間目前的狀態不允許此操作"},
		{"LEASE-024 restore with lease", domain.RoomInactive, domain.Rentable, true, "", ""},
		{"LEASE-024 deactivate without leases", domain.Rentable, domain.RoomInactive, false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateRoomTransition(tc.next, tc.from.CanTransitionTo(tc.next), tc.hasLeases)
			if tc.code != "" {
				wantRoomConflict(t, err, tc.code, tc.message)
			} else if err != nil {
				t.Errorf("%s to %s: %v", tc.from, tc.next, err)
			}
		})
	}
}

// Editing details and pricing uses the same validators regardless of lease history.
func TestLEASE_024_RoomEditValidators(t *testing.T) {
	if number, err := domain.ValidateNewRoom("103", domain.Suite); err != nil || number != "103" {
		t.Errorf("room number = %q, %v, want 103", number, err)
	}
	if err := domain.ValidateRoomRents([]domain.RoomRent{rent(domain.Quarterly, 9000, 6)}); err != nil {
		t.Errorf("change pricing: %v", err)
	}
}
