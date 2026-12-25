package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
)

func TestKnownRoomTypesAndStatuses(t *testing.T) {
	for kind, want := range map[string]bool{
		"suite": true, "shared": true, "apartment": true, "house": true, "parking": true, "": false, "rentable": false,
	} {
		if domain.RoomType(kind).Known() != want {
			t.Errorf("RoomType(%q).Known() should be %t", kind, want)
		}
	}
	for status, want := range map[string]bool{"rentable": true, "inactive": true, "": false, "suite": false} {
		if domain.RoomStatus(status).Known() != want {
			t.Errorf("RoomStatus(%q).Known() should be %t", status, want)
		}
	}
}
