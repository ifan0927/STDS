package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_044_ValidateReceipts(t *testing.T) {
	today := parseRentDate(t, "2026-01-02")
	outstanding := map[string]int{"rent": 2800, "deposit": 9300, "paid": 0}
	items := []domain.ReceiptItem{{ChargeID: "rent", Amount: 2800}, {ChargeID: "deposit", Amount: 1}}
	if errs := domain.ValidateReceipts(items, outstanding, today, today); len(errs) != 0 {
		t.Fatalf("full and partial receipts: %v", errs)
	}
	tomorrow := parseRentDate(t, "2026-01-03")
	if errs := domain.ValidateReceipts(items, outstanding, tomorrow, today); len(errs) != 1 ||
		errs[0].Code.ID() != "leasing.receipt_date_in_future" || errs[0].Field != "receivedDate" {
		t.Errorf("want a single date error for both receipts, got %v", errs)
	}
	for _, tc := range []struct {
		name, charge string
		amount       int
		kind         platform.Kind
		code, field  string
	}{
		{"LEASE-044 unknown", "other", 1, platform.KindInvalid, "leasing.receipt_charge_unknown", "items[1].chargeId"},
		{"LEASE-044 duplicate", "rent", 1, platform.KindInvalid, "platform.invalid_request", "items[1].chargeId"},
		{"LEASE-044 fully paid", "paid", 1, platform.KindConflict, "leasing.receipt_nothing_outstanding", "items[1].amount"},
		{"LEASE-044 overpayment", "deposit", 9301, platform.KindConflict, "leasing.receipt_exceeds_outstanding", "items[1].amount"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := []domain.ReceiptItem{items[0], {ChargeID: tc.charge, Amount: tc.amount}}
			errs := domain.ValidateReceipts(input, outstanding, today, today)
			if len(errs) != 1 || errs[0].Code.Kind() != tc.kind || errs[0].Code.ID() != tc.code || errs[0].Field != tc.field {
				t.Errorf("got %v, want %s at %s", errs, tc.code, tc.field)
			}
		})
	}
}
