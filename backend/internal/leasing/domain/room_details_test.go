package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_021_AmountDue(t *testing.T) {
	for _, tc := range []struct{ monthlyRent, billingHalfMonths, want int }{
		{8000, 23, 92000}, // 11.5 months
		{8500, 1, 4250},   // half a month
		{8001, 2, 8001},
		{8001, 24, 96012},
	} {
		got, err := domain.AmountDue(tc.monthlyRent, tc.billingHalfMonths)
		if err != nil || got != tc.want {
			t.Errorf("AmountDue(%d, %d) = %d, %v, want %d", tc.monthlyRent, tc.billingHalfMonths, got, err, tc.want)
		}
	}
	// 4,000.5 and 92,011.5 yuan.
	for _, tc := range []struct{ monthlyRent, billingHalfMonths int }{{8001, 1}, {8001, 23}} {
		got, err := domain.AmountDue(tc.monthlyRent, tc.billingHalfMonths)
		if err == nil || got != 0 {
			t.Errorf("AmountDue(%d, %d) = %d, %v, want an error and no rounded amount", tc.monthlyRent, tc.billingHalfMonths, got, err)
		}
	}
}

func TestKnownRentCycles(t *testing.T) {
	for cycle, want := range map[string]bool{
		"annual": true, "semiannual": true, "quarterly": true, "monthly": true, "": false, "weekly": false, "Annual": false,
	} {
		if domain.RentCycle(cycle).Known() != want {
			t.Errorf("RentCycle(%q).Known() should be %t", cycle, want)
		}
	}
}

func TestRoomNotFoundCode(t *testing.T) {
	err := domain.ErrRoomNotFound
	if err.ID() != "leasing.room_not_found" || err.Kind() != platform.KindNotFound || err.Message() != "找不到此房間" {
		t.Errorf("missing room = %s (kind %v) %q, want leasing.room_not_found (not found) 找不到此房間", err.ID(), err.Kind(), err.Message())
	}
}
