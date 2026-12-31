package domain

import (
	"strconv"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrReceiptChargeUnknown      = platform.Define("leasing.receipt_charge_unknown", platform.KindInvalid, "找不到此收款項目，請重新整理")
	ErrReceiptNothingOutstanding = platform.Define("leasing.receipt_nothing_outstanding", platform.KindConflict, "此款項已沒有未收金額")
	ErrReceiptExceedsOutstanding = platform.Define("leasing.receipt_exceeds_outstanding", platform.KindConflict, "金額超過未收金額，請重新確認")
	ErrReceiptSettleNotNeeded    = platform.Define("leasing.receipt_settle_not_needed", platform.KindInvalid, "此金額已足額，不需要結清")
	ErrReceiptPossibleDuplicate  = platform.Define("leasing.receipt_possible_duplicate", platform.KindConflict, "已有相同日期、金額與方式的收款，請確認是否重複")
)

type ReceiptItem struct {
	ChargeID string
	Amount   int
	Settle   bool
}

func ValidateReceipts(items []ReceiptItem, outstanding map[string]int, receivedDate, today Date) platform.Errors {
	var errs platform.Errors
	if receivedDate.midnightUTC().After(today.midnightUTC()) {
		errs = append(errs, platform.AtField(ErrReceiptDateInFuture, "receivedDate"))
	}
	if len(items) == 0 || len(items) > 300 {
		return append(errs, platform.AtField(platform.ErrInvalidRequest, "items"))
	}
	seen := make(map[string]bool, len(items))
	for i, item := range items {
		field := "items[" + strconv.Itoa(i) + "]"
		balance, found := outstanding[item.ChargeID]
		if seen[item.ChargeID] {
			errs = append(errs, platform.AtField(platform.ErrInvalidRequest, field+".chargeId"))
		} else if !found {
			errs = append(errs, platform.AtField(ErrReceiptChargeUnknown, field+".chargeId"))
		}
		seen[item.ChargeID] = true
		switch {
		case item.Amount <= 0:
			errs = append(errs, platform.AtField(platform.ErrInvalidRequest, field+".amount"))
		case found && balance <= 0:
			errs = append(errs, platform.AtField(ErrReceiptNothingOutstanding, field+".amount"))
		case found && item.Amount > balance:
			errs = append(errs, platform.AtField(ErrReceiptExceedsOutstanding, field+".amount"))
		case found && item.Settle && item.Amount == balance:
			errs = append(errs, platform.AtField(ErrReceiptSettleNotNeeded, field+".settle"))
		}
	}
	return errs
}

// recorded contains only prior payments for this lease, date and method.
func ValidateReceiptDuplicates(items []ReceiptItem, recorded map[int]bool) platform.Errors {
	var errs platform.Errors
	for i, item := range items {
		if recorded[item.Amount] {
			field := "items[" + strconv.Itoa(i) + "].amount"
			errs = append(errs, platform.AtField(ErrReceiptPossibleDuplicate, field))
		}
	}
	return errs
}
