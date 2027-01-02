package application

import (
	"context"
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
)

type renewalScheduleStore struct {
	LeaseStore
	schedule RentSchedule
}

func (s renewalScheduleStore) LeaseRentSchedule(context.Context, string) (RentSchedule, error) {
	return s.schedule, nil
}

func TestLEASE_048_RenewalMergedOnlyForFullPeriod(t *testing.T) {
	march := func(day int) time.Time { return time.Date(2026, time.March, day, 0, 0, 0, 0, time.UTC) }
	terms := domain.RoomRent{Cycle: domain.Monthly, MonthlyRent: 5800, BillingHalfMonths: 2}
	periods, err := domain.CalculateRentPeriods(calendarDate(march(1)), calendarDate(march(11)), terms)
	if err != nil {
		t.Fatal(err)
	}
	unpaid := domain.RentCharge{
		ChargeID: "march", RentPeriod: periods[0], MonthlyRent: terms.MonthlyRent, OriginalAmount: periods[0].AmountDue,
		Cycle: domain.Monthly, BillingHalfMonths: 2, FullPeriodStartDate: periods[0].StartDate,
	}
	cases := leaseCases{store: renewalScheduleStore{schedule: RentSchedule{Terms: terms, Charges: []domain.RentCharge{unpaid}}}}
	for _, tc := range []struct {
		day    int
		merged bool
	}{{20, false}, {31, true}} {
		input := RenewalInput{LeaseID: "lease", EndDate: march(tc.day), MonthlyRent: 6000}
		got, err := cases.calculateRenewal(t.Context(), input)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.ReplacedIDs) != 1 || got.ReplacedIDs[0] != "march" || len(got.NewPeriods) != 1 {
			t.Fatalf("expected one replacement for March, got %+v", got)
		}
		p := got.NewPeriods[0]
		if !p.StartDate.Equal(march(1)) || !p.EndDate.Equal(input.EndDate) || p.Merged != tc.merged {
			t.Errorf("renew to March %d: want period from March 1 with merged=%t, got %+v", tc.day, tc.merged, p)
		}
	}
}
