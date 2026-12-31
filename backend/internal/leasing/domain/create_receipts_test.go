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

func TestLEASE_040_ValidateSettlement(t *testing.T) {
	today := parseRentDate(t, "2026-01-02")
	item := domain.ReceiptItem{ChargeID: "rent", Amount: 5000, Settle: true}
	for _, tc := range []struct {
		name        string
		balance     int
		kind        platform.Kind
		code, field string
	}{
		{"LEASE-040 full amount", 5000, platform.KindInvalid, "leasing.receipt_settle_not_needed", "items[0].settle"},
		{"LEASE-040 already settled", 0, platform.KindConflict, "leasing.receipt_nothing_outstanding", "items[0].amount"},
		{"LEASE-040 overpayment", 4999, platform.KindConflict, "leasing.receipt_exceeds_outstanding", "items[0].amount"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := domain.ValidateReceipts([]domain.ReceiptItem{item}, map[string]int{"rent": tc.balance}, today, today)
			if len(errs) != 1 || errs[0].Code.Kind() != tc.kind || errs[0].Code.ID() != tc.code || errs[0].Field != tc.field {
				t.Errorf("got %v, want %s at %s", errs, tc.code, tc.field)
			}
		})
	}
	errs := domain.ValidateReceipts([]domain.ReceiptItem{item}, map[string]int{"rent": 5800}, today, today)
	if len(errs) != 0 {
		t.Errorf("settling a short payment: %v", errs)
	}
}

func TestLEASE_040_SettlementErrorOrder(t *testing.T) {
	today := parseRentDate(t, "2026-01-02")
	tomorrow := parseRentDate(t, "2026-01-03")
	items := []domain.ReceiptItem{
		{ChargeID: "unknown", Amount: 0},
		{ChargeID: "rent", Amount: 2800, Settle: true},
		{ChargeID: "rent", Amount: 2800, Settle: true},
	}
	errs := domain.ValidateReceipts(items, map[string]int{"rent": 2800}, tomorrow, today)
	want := []struct{ field, code string }{
		{"receivedDate", "leasing.receipt_date_in_future"},
		{"items[0].chargeId", "leasing.receipt_charge_unknown"},
		{"items[0].amount", "platform.invalid_request"},
		{"items[1].settle", "leasing.receipt_settle_not_needed"},
		{"items[2].chargeId", "platform.invalid_request"},
		{"items[2].settle", "leasing.receipt_settle_not_needed"},
	}
	if len(errs) != len(want) {
		t.Fatalf("got %v, want %v", errs, want)
	}
	for i, e := range errs {
		if e.Field != want[i].field || e.Code.ID() != want[i].code {
			t.Errorf("error %d = %v, want %v", i, e, want[i])
		}
	}
}

func TestLEASE_045_DuplicateReceiptAmounts(t *testing.T) {
	items := []domain.ReceiptItem{
		{ChargeID: "first", Amount: 1000},
		{ChargeID: "second", Amount: 2000},
		{ChargeID: "third", Amount: 1000},
	}
	if errs := domain.ValidateReceiptDuplicates(items, nil); len(errs) != 0 {
		t.Errorf("equal amounts within the request: %v", errs)
	}
	errs := domain.ValidateReceiptDuplicates(items, map[int]bool{1000: true})
	want := []string{"items[0].amount", "items[2].amount"}
	if len(errs) != len(want) {
		t.Fatalf("got %v, want warnings at %v", errs, want)
	}
	for i, e := range errs {
		if e.Code.Kind() != platform.KindConflict || e.Code.ID() != "leasing.receipt_possible_duplicate" || e.Field != want[i] {
			t.Errorf("error %d = %v, want duplicate at %s", i, e, want[i])
		}
	}
}
