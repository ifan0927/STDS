package domain

import (
	"slices"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrLeaseTooLong        = platform.Define("leasing.lease_too_long", platform.KindInvalid, "租期最長 20 年")
	ErrLeaseCycleNotPriced = platform.Define("leasing.lease_cycle_not_priced", platform.KindConflict, "此房間沒有這個繳法的定價，請重新選擇")
	ErrLeaseDueNotWhole    = platform.Define("leasing.lease_due_not_whole", platform.KindInvalid, "每期應繳必須是整數元，請調整月租金")
)

type RentPreview struct {
	BillingHalfMonths int
	Periods           []RentPeriod
	TotalAmount       int
}

// PreviewRentPeriods applies the lease's monthly rent to the room's billing
// months without changing the room price (LEASE-032).
func PreviewRentPeriods(start, end Date, cycle RentCycle, monthlyRent int, prices []RoomRent) (RentPreview, error) {
	rent, err := previewRentTerms(start, end, cycle, monthlyRent, prices)
	if err != nil {
		return RentPreview{}, err
	}
	periods, err := CalculateRentPeriods(start, end, rent)
	if err != nil {
		return RentPreview{}, err
	}
	out := RentPreview{BillingHalfMonths: rent.BillingHalfMonths, Periods: periods}
	for _, p := range periods {
		out.TotalAmount += p.AmountDue
	}
	return out, nil
}

func previewRentTerms(start, end Date, cycle RentCycle, monthlyRent int, prices []RoomRent) (RoomRent, error) {
	errs := validateRentDates(start, end)
	// The lease includes its last day, so the 20-year boundary is exclusive.
	if len(errs) == 0 && !end.midnightUTC().Before(start.monthBoundary(20*12)) {
		errs = append(errs, platform.AtField(ErrLeaseTooLong, "endDate"))
	}

	i := slices.IndexFunc(prices, func(price RoomRent) bool { return price.Cycle == cycle })
	if !cycle.Known() {
		errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "cycle"))
	} else if i < 0 {
		errs = append(errs, platform.AtField(ErrLeaseCycleNotPriced, "cycle"))
	}
	if monthlyRent <= 0 {
		errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "monthlyRent"))
	} else if i >= 0 {
		if _, err := AmountDue(monthlyRent, prices[i].BillingHalfMonths); err != nil {
			errs = append(errs, platform.AtField(ErrLeaseDueNotWhole, "monthlyRent"))
		}
	}
	if len(errs) > 0 {
		return RoomRent{}, errs
	}

	rent := prices[i]
	rent.MonthlyRent = monthlyRent
	return rent, nil
}
