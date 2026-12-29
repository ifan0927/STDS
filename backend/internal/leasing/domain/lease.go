package domain

import (
	"slices"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrLeaseRoomUnknown          = platform.Define("leasing.lease_room_unknown", platform.KindInvalid, "找不到此房間，請重新選擇")
	ErrLeaseTenantUnknown        = platform.Define("leasing.lease_tenant_unknown", platform.KindInvalid, "找不到此客戶，請重新選擇")
	ErrLeaseBillingMonthsChanged = platform.Define("leasing.lease_billing_months_changed", platform.KindConflict, "此房間的計費月數已變更，請重新確認租金")
	ErrLeasePeriodOverlap        = platform.Define("leasing.lease_period_overlap", platform.KindConflict, "此房間在這段期間已有租約")
	ErrLeaseDueZero              = platform.Define("leasing.lease_due_zero", platform.KindInvalid, "月租金太低，有一期的應繳是 0 元，請調整月租金")
)

// LeaseRentPeriods applies the additional checks required to save a preview.
func LeaseRentPeriods(start, end Date, rent RoomRent, prices []RoomRent) ([]RentPeriod, error) {
	preview, err := PreviewRentPeriods(start, end, rent.Cycle, rent.MonthlyRent, prices)
	errs := platform.AsErrors(err)
	if err != nil && len(errs) == 0 {
		return nil, err
	}
	// A stale price must also be reported when other fields prevent a preview.
	for _, price := range prices {
		if price.Cycle == rent.Cycle && price.BillingHalfMonths != rent.BillingHalfMonths {
			errs = append(errs, platform.AtField(ErrLeaseBillingMonthsChanged, "billingHalfMonths"))
			break
		}
	}
	if slices.ContainsFunc(preview.Periods, func(p RentPeriod) bool { return p.AmountDue == 0 }) {
		errs = append(errs, platform.AtField(ErrLeaseDueZero, "monthlyRent"))
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return preview.Periods, nil
}
