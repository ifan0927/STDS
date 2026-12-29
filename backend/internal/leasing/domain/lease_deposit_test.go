package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
)

func TestLEASE_035_LeaseDeposit(t *testing.T) {
	for _, tc := range []struct {
		name, start string
		amount      int
		charge      bool
	}{
		{"LEASE-035 positive deposit", "2026-02-17", 11600, true},
		{"LEASE-035 zero deposit", "2026-07-31", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := parseRentDate(t, tc.start)
			got, charge := domain.LeaseDeposit(start, tc.amount)
			want := domain.Deposit{Amount: tc.amount, DueDate: start}
			if got != want || charge != tc.charge {
				t.Errorf("deposit = %+v, charge = %t, want %+v, %t", got, charge, want, tc.charge)
			}
		})
	}
}
