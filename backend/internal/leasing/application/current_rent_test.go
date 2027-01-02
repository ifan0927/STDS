package application

import (
	"testing"
	"time"
)

func TestLEASE_047_CurrentRent(t *testing.T) {
	first := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	period := func(month, rent, halfMonths int) LeaseCharge {
		return LeaseCharge{
			Kind: "rent", MonthlyRent: rent, BillingHalfMonths: halfMonths,
			RentPeriod: RentPeriod{StartDate: first.AddDate(0, month-1, 0)},
		}
	}
	charges := []LeaseCharge{
		period(1, 5800, 2), period(2, 5800, 2), period(3, 6000, 6), period(6, 6200, 2), {Kind: "deposit"},
	}
	for _, tc := range []struct {
		name                   string
		day                    string
		rent, halfMonths, next int
		start                  string
	}{
		{"before lease", "2025-12-31", 5800, 2, 6000, "2026-03-01"},
		{"two future changes", "2026-01-01", 5800, 2, 6000, "2026-03-01"},
		{"day before", "2026-02-28", 5800, 2, 6000, "2026-03-01"},
		{"effective date", "2026-03-01", 6000, 6, 6200, "2026-06-01"},
		{"day after", "2026-03-02", 6000, 6, 6200, "2026-06-01"},
		{"last period", "2026-06-30", 6200, 2, 0, ""},
		{"expired", "2026-07-01", 6200, 2, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			today, err := time.Parse(time.DateOnly, tc.day)
			if err != nil {
				t.Fatal(err)
			}
			lease := LeaseDetails{Charges: charges}
			months := lease.describeRent(today)
			if lease.MonthlyRent != tc.rent || months != tc.halfMonths {
				t.Errorf("rent=%d half months=%d", lease.MonthlyRent, months)
			}
			next := lease.NextRent
			if tc.next == 0 {
				if next != nil {
					t.Errorf("unexpected next rent %+v", next)
				}
			} else if next == nil || next.MonthlyRent != tc.next || next.StartDate.Format(time.DateOnly) != tc.start {
				t.Errorf("next=%+v, want %d on %s", next, tc.next, tc.start)
			}
		})
	}
}
