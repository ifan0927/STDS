package domain_test

import (
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_035_ValidateDepositReceipt(t *testing.T) {
	now := time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC)
	today := domain.TaipeiDate(now)
	for _, tc := range []struct {
		name                       string
		amount                     int
		date, code, message, field string
	}{
		{"LEASE-035 zero with receipt", 0, "2026-01-01", "leasing.deposit_receipt_not_expected",
			"押金為 0，不能記錄收款", "deposit.receipt"},
		{"LEASE-035 tomorrow", 9300, "2026-01-03", "leasing.receipt_date_in_future",
			"收款日期不可晚於今天", "deposit.receipt.receivedDate"},
		{"LEASE-035 Taipei today", 9300, "2026-01-02", "", "", ""},
		{"LEASE-035 yesterday", 9300, "2026-01-01", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := domain.ValidateDepositReceipt(tc.amount, parseRentDate(t, tc.date), today)
			if tc.code == "" {
				if len(errs) != 0 {
					t.Errorf("unexpected receipt errors: %v", errs)
				}
				return
			}
			if len(errs) != 1 || errs[0].Code.Kind() != platform.KindInvalid || errs[0].Code.ID() != tc.code ||
				errs[0].Code.Message() != tc.message || errs[0].Field != tc.field {
				t.Errorf("got %v, want %s (%s) at %s", errs, tc.code, tc.message, tc.field)
			}
		})
	}
}
