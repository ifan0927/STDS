package domain

import (
	"math"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrChargeNotFound        = platform.Define("leasing.charge_not_found", platform.KindNotFound, "找不到此收款項目")
	ErrChargeHasReceipts     = platform.Define("leasing.charge_has_receipts", platform.KindConflict, "此款項已有收款，請先作廢收款紀錄")
	ErrChargeAmountUnchanged = platform.Define("leasing.charge_amount_unchanged", platform.KindInvalid, "應繳金額沒有變更")
)

func ValidateChargeAdjustment(current, amount int, hasReceipts bool) *platform.Error {
	switch {
	case hasReceipts:
		return platform.New(ErrChargeHasReceipts)
	case amount < 0 || amount > math.MaxInt32:
		return platform.AtField(platform.ErrInvalidRequest, "amount")
	case amount == current:
		return platform.AtField(ErrChargeAmountUnchanged, "amount")
	}
	return nil
}
