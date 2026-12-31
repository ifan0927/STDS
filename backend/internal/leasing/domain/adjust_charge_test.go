package domain_test

import (
	"math"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_042_ValidateChargeAdjustment(t *testing.T) {
	for _, tc := range []struct {
		name            string
		current, amount int
		receipts        bool
		kind            platform.Kind
		code, field     string
	}{
		{"LEASE-042 waive", 5800, 0, false, 0, "", ""},
		{"LEASE-042 restore", 0, 5800, false, 0, "", ""},
		{"LEASE-042 maximum", 5800, math.MaxInt32, false, 0, "", ""},
		{"LEASE-042 paid", 5800, 5500, true, platform.KindConflict, "leasing.charge_has_receipts", ""},
		{"LEASE-042 unchanged", 5500, 5500, false, platform.KindInvalid, "leasing.charge_amount_unchanged", "amount"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateChargeAdjustment(tc.current, tc.amount, tc.receipts)
			if tc.code == "" {
				if err != nil {
					t.Errorf("adjust %d to %d: %v", tc.current, tc.amount, err)
				}
				return
			}
			if err == nil || err.Code.Kind() != tc.kind || err.Code.ID() != tc.code || err.Field != tc.field {
				t.Errorf("got %v, want %s at %q", err, tc.code, tc.field)
			}
		})
	}
}
