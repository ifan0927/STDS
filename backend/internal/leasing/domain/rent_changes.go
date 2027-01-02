package domain

import (
	"slices"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrRenewalPropertyEnded  = platform.Define("leasing.renewal_property_ended", platform.KindConflict, "此物業已結束代管，不能續約，請先恢復代管")
	ErrLeaseChangeOutdated   = platform.Define("leasing.lease_change_outdated", platform.KindConflict, "租約資料已變更，請重新確認變更前後對照")
	ErrRentPeriodUnavailable = platform.Define("leasing.rent_period_unavailable", platform.KindConflict, "此期別已有收款或已變更，請重新選擇")
	ErrLeaseRentUnchanged    = platform.Define("leasing.lease_rent_unchanged", platform.KindInvalid, "月租金沒有變更")
	ErrRenewalEndNotLater    = platform.Define("leasing.renewal_end_not_later", platform.KindInvalid, "新到期日須晚於目前的到期日")
)

// RentCharge is one active rent charge. OriginalAmount precedes any manual
// adjustment. ReceiptCount includes the receipts counted in VoidedCount.
type RentCharge struct {
	RentPeriod
	ChargeID                  string
	MonthlyRent               int
	OriginalAmount            int
	ReceiptCount, VoidedCount int
	Adjusted, Supplement      bool
}

// A stored period may start on a clamped day. Its next boundary still uses
// the original lease day, even if the amount has reached the full-period cap.
func (p RentPeriod) EndsEarly(start Date, cycle RentCycle) bool {
	offset := (p.StartDate.Year-start.Year)*12 + int(p.StartDate.Month-start.Month)
	return p.EndDate.midnightUTC().AddDate(0, 0, 1).Before(start.monthBoundary(offset + cycle.maxHalfMonths()/2))
}

func (c *RentCharge) DerivePartial(leaseStart Date, cycle RentCycle) {
	c.Partial = c.Supplement || c.EndsEarly(leaseStart, cycle)
}

func (c RentCharge) hasReceipts() bool {
	return c.ReceiptCount > c.VoidedCount
}

type RentChange struct {
	ReplacedIDs     []string
	New             []RentCharge
	KeptAdjustedIDs []string
	WithReceipts    int
}

func (change RentChange) TotalAmount(charges []RentCharge) int {
	total := 0
	for _, c := range charges {
		if !slices.Contains(change.ReplacedIDs, c.ChargeID) {
			total += c.AmountDue
		}
	}
	for _, c := range change.New {
		total += c.AmountDue
	}
	return total
}

func (change *RentChange) add(period RentPeriod, monthlyRent int, supplement bool) error {
	if period.AmountDue == 0 && !supplement {
		return platform.AtField(ErrLeaseDueZero, "monthlyRent")
	}
	change.New = append(change.New, RentCharge{
		RentPeriod: period, MonthlyRent: monthlyRent, OriginalAmount: period.AmountDue, Supplement: supplement,
	})
	return nil
}

// In date order, a split period consists of one original charge followed
// immediately by one or more supplements. Voiding a receipt keeps that split.
func CanStartRentAdjustment(hasReceipts, supplement, followedBySupplement bool) bool {
	return !hasReceipts && !supplement && !followedBySupplement
}

func canAdjustPeriod(charges []RentCharge, i int) bool {
	return CanStartRentAdjustment(charges[i].hasReceipts(), charges[i].Supplement,
		i+1 < len(charges) && charges[i+1].Supplement)
}

// AdjustRent expects the lease's active rent charges in chronological order.
// Only the selected charge and those after it participate in the counts (LEASE-047).
func AdjustRent(charges []RentCharge, rent RoomRent, fromChargeID string, monthlyRent int) (RentChange, error) {
	from := slices.IndexFunc(charges, func(c RentCharge) bool { return c.ChargeID == fromChargeID })
	if from < 0 || !canAdjustPeriod(charges, from) {
		return RentChange{}, platform.AtField(ErrRentPeriodUnavailable, "fromChargeId")
	}
	if monthlyRent <= 0 {
		return RentChange{}, platform.AtField(platform.ErrInvalidRequest, "monthlyRent")
	}
	full, err := AmountDue(monthlyRent, rent.BillingHalfMonths)
	if err != nil {
		return RentChange{}, platform.AtField(ErrLeaseDueNotWhole, "monthlyRent")
	}

	var change RentChange
	for i := from; i < len(charges); i++ {
		c := charges[i]
		switch {
		case c.hasReceipts():
			change.WithReceipts++
			continue
		case !canAdjustPeriod(charges, i):
			continue
		case c.Adjusted:
			change.KeptAdjustedIDs = append(change.KeptAdjustedIDs, c.ChargeID)
			continue
		}

		p := c.RentPeriod
		p.AmountDue = full
		if p.Partial {
			// Keep the original lease day even if this period started in February.
			start := charges[0].StartDate
			offset := (p.StartDate.Year-start.Year)*12 + int(p.StartDate.Month-start.Month)
			until := p.EndDate.midnightUTC().AddDate(0, 0, 1)
			p.AmountDue = partialRent(start, offset, until, monthlyRent, full)
		}
		if p.AmountDue == c.AmountDue && monthlyRent == c.MonthlyRent {
			continue
		}
		if err := change.add(p, monthlyRent, false); err != nil {
			return RentChange{}, err
		}
		change.ReplacedIDs = append(change.ReplacedIDs, c.ChargeID)
	}
	if len(change.New) == 0 {
		return RentChange{}, platform.AtField(ErrLeaseRentUnchanged, "monthlyRent")
	}
	return change, nil
}

// RenewRent expects the lease's active rent charges in chronological order.
// The first charge of an unfinished period supplies its rate (LEASE-048).
func RenewRent(charges []RentCharge, rent RoomRent, endDate Date, monthlyRent int) (RentChange, error) {
	if len(charges) == 0 {
		return RentChange{}, platform.New(platform.ErrInvalidRequest)
	}
	last := charges[len(charges)-1]
	if !endDate.midnightUTC().After(last.EndDate.midnightUTC()) {
		return RentChange{}, platform.AtField(ErrRenewalEndNotLater, "endDate")
	}

	// Use the lease's own billing terms and original start day. A supplement
	// splits a period into charges without shifting any later boundaries.
	start := charges[0].StartDate
	preview, err := PreviewRentPeriods(start, endDate, rent.Cycle, monthlyRent, []RoomRent{rent})
	if err != nil {
		return RentChange{}, err
	}
	var change RentChange
	for _, c := range charges {
		if c.hasReceipts() {
			change.WithReceipts++
		}
	}
	currentEnd := last.EndDate.midnightUTC()
	for _, p := range preview.Periods {
		if !p.EndDate.midnightUTC().After(currentEnd) {
			continue
		}
		if !p.StartDate.midnightUTC().After(currentEnd) {
			if err := change.extendPeriod(charges, rent, p); err != nil {
				return RentChange{}, err
			}
			continue
		}
		if err := change.add(p, monthlyRent, false); err != nil {
			return RentChange{}, err
		}
	}
	return change, nil
}

func (change *RentChange) extendPeriod(charges []RentCharge, rent RoomRent, period RentPeriod) error {
	first := slices.IndexFunc(charges, func(c RentCharge) bool { return c.StartDate == period.StartDate })
	if first < 0 {
		return platform.New(platform.ErrInvalidRequest)
	}
	segments := charges[first:]
	// The lease rate may have changed since this billing period began.
	rent.MonthlyRent = segments[0].MonthlyRent
	periods, err := CalculateRentPeriods(charges[0].StartDate, period.EndDate, rent)
	if err != nil {
		return err
	}
	p := periods[len(periods)-1]
	last := segments[len(segments)-1]
	from := last.StartDate
	if last.hasReceipts() {
		from = dateFromTime(last.EndDate.midnightUTC().AddDate(0, 0, 1))
	} else {
		change.ReplacedIDs = append(change.ReplacedIDs, last.ChargeID)
		if !last.Supplement {
			return change.add(p, rent.MonthlyRent, false)
		}
		// Replace the unpaid supplement from its original start date.
		segments = segments[:len(segments)-1]
	}

	// Subtract only the retained segments of this billing period, at their
	// original amounts so a manual discount is never charged back.
	for _, c := range segments {
		p.AmountDue -= c.OriginalAmount
	}
	p.StartDate = from
	p.DueDate = from
	p.Partial = true
	return change.add(p, rent.MonthlyRent, true)
}
