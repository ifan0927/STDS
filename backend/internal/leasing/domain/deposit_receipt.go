package domain

import platform "stds/backend/internal/platform/domain"

var (
	ErrDepositReceiptNotExpected = platform.Define("leasing.deposit_receipt_not_expected", platform.KindInvalid, "押金為 0，不能記錄收款")
	ErrReceiptDateInFuture       = platform.Define("leasing.receipt_date_in_future", platform.KindInvalid, "收款日期不可晚於今天")
)

func ValidateDepositReceipt(amount int, receivedDate, today Date) platform.Errors {
	var errs platform.Errors
	if amount == 0 {
		errs = append(errs, platform.AtField(ErrDepositReceiptNotExpected, "deposit.receipt"))
	}
	if receivedDate.midnightUTC().After(today.midnightUTC()) {
		errs = append(errs, platform.AtField(ErrReceiptDateInFuture, "deposit.receipt.receivedDate"))
	}
	return errs
}
