package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
)

func TestLEASE_047_StoredPeriodBoundaries(t *testing.T) {
	for _, tc := range []struct {
		start, end string
		cycle      domain.RentCycle
		early      bool
	}{
		{"2026-02-28", "2026-03-30", domain.Monthly, false},
		{"2026-02-28", "2026-03-29", domain.Monthly, true},
		{"2026-04-30", "2026-07-30", domain.Quarterly, false},
		{"2026-04-30", "2026-07-29", domain.Quarterly, true},
	} {
		period := domain.RentPeriod{StartDate: parseRentDate(t, tc.start), EndDate: parseRentDate(t, tc.end)}
		if period.EndsEarly(parseRentDate(t, "2026-01-31"), tc.cycle) != tc.early {
			t.Errorf("%s to %s, %s: want early = %t", tc.start, tc.end, tc.cycle, tc.early)
		}
	}
}

func TestLEASE_047_PreviewTotalKeepsManualAmount(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	charges := rentCharges(t, "2026-01-01", "2026-03-31", r, false)
	charges[1].Adjusted, charges[1].AmountDue = true, 5000
	charges[2].ReceiptCount = 1
	change, err := domain.AdjustRent(charges, r, charges[0].ChargeID, 6000)
	if err != nil || change.TotalAmount(charges) != 16800 {
		t.Errorf("total = %d, %v, want 6000 + 5000 + 5800", change.TotalAmount(charges), err)
	}
}
