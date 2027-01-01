package domain

import (
	"slices"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrLeaseNotFound               = platform.Define("leasing.lease_not_found", platform.KindNotFound, "找不到此租約")
	ErrLeaseAlreadyVoided          = platform.Define("leasing.lease_already_voided", platform.KindConflict, "此租約已作廢")
	ErrLeaseHasRentReceipts        = platform.Define("leasing.lease_has_rent_receipts", platform.KindConflict, "此租約已有租金收款，請先作廢收款紀錄，再作廢租約")
	ErrLeaseRoomUnknown            = platform.Define("leasing.lease_room_unknown", platform.KindInvalid, "找不到此房間，請重新選擇")
	ErrLeasePropertyEnded          = platform.Define("leasing.lease_property_ended", platform.KindConflict, "此物業已結束代管，不能新增租約")
	ErrLeaseRoomInactive           = platform.Define("leasing.lease_room_inactive", platform.KindConflict, "此房間已停用，不能新增租約")
	ErrLeaseTenantUnknown          = platform.Define("leasing.lease_tenant_unknown", platform.KindInvalid, "找不到此客戶，請重新選擇")
	ErrLeaseTenantPhoneRequired    = platform.Define("leasing.lease_tenant_phone_required", platform.KindInvalid, "此客戶沒有電話，請先補上客戶資料")
	ErrLeaseTenantIdentityRequired = platform.Define("leasing.lease_tenant_identity_required", platform.KindInvalid, "此客戶沒有證號，請先補上客戶資料")
	ErrLeaseBillingMonthsChanged   = platform.Define("leasing.lease_billing_months_changed", platform.KindConflict, "此房間的計費月數已變更，請重新確認租金")
	ErrLeasePeriodOverlap          = platform.Define("leasing.lease_period_overlap", platform.KindConflict, "此房間在這段期間已有租約")
	ErrLeaseDueZero                = platform.Define("leasing.lease_due_zero", platform.KindInvalid, "月租金太低，有一期的應繳是 0 元，請調整月租金")
)

func ValidateLeaseVoid(hasRentReceipts bool, reason string) (string, *platform.Error) {
	if hasRentReceipts {
		return "", platform.New(ErrLeaseHasRentReceipts)
	}
	return ValidateVoidReason(reason)
}

func ValidateLeaseRoom(property PropertyStatus, room RoomStatus) *platform.Error {
	if property == Ended {
		return platform.AtField(ErrLeasePropertyEnded, "roomId")
	}
	if room == RoomInactive {
		return platform.AtField(ErrLeaseRoomInactive, "roomId")
	}
	return nil
}

func ValidateLeaseTenant(phones []string, identityType string) platform.Errors {
	var errs platform.Errors
	if len(phones) == 0 {
		errs = append(errs, platform.AtField(ErrLeaseTenantPhoneRequired, "tenantId"))
	}
	if identityType == "" {
		errs = append(errs, platform.AtField(ErrLeaseTenantIdentityRequired, "tenantId"))
	}
	return errs
}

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
