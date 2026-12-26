package domain_test

import (
	"math"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func rent(cycle domain.RentCycle, amount, halves int) domain.RoomRent {
	return domain.RoomRent{Cycle: cycle, MonthlyRent: amount, BillingHalfMonths: halves}
}

func TestLEASE_020_RoomRentLimits(t *testing.T) {
	for _, tc := range []struct {
		cycle domain.RentCycle
		max   int
	}{
		{domain.Annual, 24}, {domain.Semiannual, 12}, {domain.Quarterly, 6}, {domain.Monthly, 2},
	} {
		for _, halves := range []int{1, tc.max} {
			if err := domain.ValidateRoomRents([]domain.RoomRent{rent(tc.cycle, 8000, halves)}); err != nil {
				t.Errorf("%s with %d half months: %v", tc.cycle, halves, err)
			}
		}
		for _, halves := range []int{-1, 0, tc.max + 1} {
			err := domain.ValidateRoomRents([]domain.RoomRent{rent(tc.cycle, 8000, halves)})
			errs := platform.AsErrors(err)
			if len(errs) != 1 {
				t.Fatalf("%s with %d half months: got %v, want one error", tc.cycle, halves, err)
			}
			wantRoomFieldError(t, errs[0], "rents[0].billingHalfMonths",
				"leasing.room_rent_months_out_of_range", "計費月數不能超過這種繳法的月數")
		}
	}
	// The database upper bound belongs to the contract only.
	if err := domain.ValidateRoomRents([]domain.RoomRent{rent(domain.Monthly, math.MaxInt32+1, 2)}); err != nil {
		t.Error(err)
	}
}

func TestLEASE_020_RoomRentErrors(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		rents                []domain.RoomRent
		field, code, message string
	}{
		{"LEASE-020 omitted", nil, "rents", "leasing.room_rents_required", "至少填一種繳法"},
		{"LEASE-020 empty", []domain.RoomRent{}, "rents", "leasing.room_rents_required", "至少填一種繳法"},
		{"LEASE-020 repeated", []domain.RoomRent{rent(domain.Monthly, 8000, 2), rent(domain.Monthly, 9000, 1)},
			"rents[1].cycle", "leasing.room_rent_cycle_repeated", "同一種繳法只能填一次"},
		{"LEASE-020 zero", []domain.RoomRent{rent(domain.Monthly, 0, 2)},
			"rents[0].monthlyRent", "leasing.room_rent_amount_not_positive", "月租金要大於 0"},
		{"LEASE-020 negative", []domain.RoomRent{rent(domain.Annual, -1, 23)},
			"rents[0].monthlyRent", "leasing.room_rent_amount_not_positive", "月租金要大於 0"},
		{"LEASE-021 fractional due", []domain.RoomRent{rent(domain.Annual, 8001, 23)},
			"rents[0].billingHalfMonths", "leasing.room_rent_due_not_whole", "每期應繳必須是整數元，請調整月租金或計費月數"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateRoomRents(tc.rents)
			errs := platform.AsErrors(err)
			if len(errs) != 1 {
				t.Fatalf("got %v, want one error", err)
			}
			wantRoomFieldError(t, errs[0], tc.field, tc.code, tc.message)
		})
	}
}

func TestLEASE_021_RoomRentValidationOrder(t *testing.T) {
	if err := domain.ValidateRoomRents([]domain.RoomRent{rent(domain.Annual, 8000, 23)}); err != nil {
		t.Error(err)
	}
	// All three products are odd. Only the last row has valid inputs.
	err := domain.ValidateRoomRents([]domain.RoomRent{
		rent(domain.Monthly, -1, 3), rent(domain.Quarterly, 8001, 7), rent(domain.Annual, 8001, 23),
	})
	errs := platform.AsErrors(err)
	want := map[string]string{
		"rents[0].monthlyRent":       "leasing.room_rent_amount_not_positive",
		"rents[0].billingHalfMonths": "leasing.room_rent_months_out_of_range",
		"rents[1].billingHalfMonths": "leasing.room_rent_months_out_of_range",
		"rents[2].billingHalfMonths": "leasing.room_rent_due_not_whole",
	}
	for _, e := range errs {
		if code, ok := want[e.Field]; !ok || code != e.Code.ID() {
			t.Errorf("unexpected error %v", e)
		}
		delete(want, e.Field)
	}
	if len(want) != 0 {
		t.Errorf("missing errors %v", want)
	}
}
