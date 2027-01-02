package domain

import (
	"slices"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrRenewalPropertyEnded   = platform.Define("leasing.renewal_property_ended", platform.KindConflict, "此物業已結束代管，不能續約，請先恢復代管")
	ErrLeaseChangeOutdated    = platform.Define("leasing.lease_change_outdated", platform.KindConflict, "租約資料已變更，請重新確認變更前後對照")
	ErrRentPeriodUnavailable  = platform.Define("leasing.rent_period_unavailable", platform.KindConflict, "此期別已有收款或已變更，請重新選擇")
	ErrNoAdjustableRentPeriod = platform.Define("leasing.no_adjustable_rent_period", platform.KindInvalid, "所選期別之後都已收款或手動調整過，沒有可以調整的期別")
	ErrLeaseRentUnchanged     = platform.Define("leasing.lease_rent_unchanged", platform.KindInvalid, "月租金沒有變更")
	ErrRenewalEndNotLater     = platform.Define("leasing.renewal_end_not_later", platform.KindInvalid, "新到期日須晚於目前的到期日")
)

// RentCharge is one active rent charge. OriginalAmount precedes any manual
// adjustment. ReceiptCount includes the receipts counted in VoidedCount.
type RentCharge struct {
	RentPeriod
	ChargeID                       string
	Cycle                          RentCycle
	MonthlyRent, BillingHalfMonths int
	FullPeriodStartDate            Date
	OriginalAmount                 int
	ReceiptCount, VoidedCount      int
	Adjusted, Supplement           bool
}

// A stored period may start on a clamped day. Its next boundary still uses
// the original lease day, even if the amount has reached the full-period cap.
func (p RentPeriod) EndsEarly(start Date, cycle RentCycle) bool {
	offset := p.StartDate.monthsSince(start)
	return p.EndDate.midnightUTC().AddDate(0, 0, 1).Before(start.monthBoundary(offset + cycle.maxHalfMonths()/2))
}

func (c *RentCharge) DerivePartial(leaseStart Date) {
	c.Partial = c.Supplement || c.EndsEarly(leaseStart, c.Cycle)
}

func (c RentCharge) terms() RoomRent {
	return RoomRent{Cycle: c.Cycle, MonthlyRent: c.MonthlyRent, BillingHalfMonths: c.BillingHalfMonths}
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

func (change *RentChange) add(period RentPeriod, rent RoomRent, fullStart Date) error {
	supplement := period.StartDate != fullStart
	if period.AmountDue == 0 && !supplement {
		return platform.AtField(ErrLeaseDueZero, "monthlyRent")
	}
	change.New = append(change.New, RentCharge{
		RentPeriod: period, OriginalAmount: period.AmountDue, Supplement: supplement, FullPeriodStartDate: fullStart,
		Cycle: rent.Cycle, MonthlyRent: rent.MonthlyRent, BillingHalfMonths: rent.BillingHalfMonths,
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
func AdjustRent(charges []RentCharge, fromChargeID string, monthlyRent int) (RentChange, error) {
	from := slices.IndexFunc(charges, func(c RentCharge) bool { return c.ChargeID == fromChargeID })
	if from < 0 || !canAdjustPeriod(charges, from) {
		return RentChange{}, platform.AtField(ErrRentPeriodUnavailable, "fromChargeId")
	}
	if monthlyRent <= 0 {
		return RentChange{}, platform.AtField(platform.ErrInvalidRequest, "monthlyRent")
	}

	var change RentChange
	adjustable := false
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

		adjustable = true
		full, err := AmountDue(monthlyRent, c.BillingHalfMonths)
		if err != nil {
			return RentChange{}, platform.AtField(ErrLeaseDueNotWhole, "monthlyRent")
		}
		p := c.RentPeriod
		p.AmountDue = full
		if p.Partial {
			// Keep the original lease day even if this period started in February.
			start := charges[0].StartDate
			offset := p.StartDate.monthsSince(start)
			until := p.EndDate.midnightUTC().AddDate(0, 0, 1)
			p.AmountDue = partialRent(start, offset, until, monthlyRent, full)
		}
		if p.AmountDue == c.AmountDue && monthlyRent == c.MonthlyRent {
			continue
		}
		terms := c.terms()
		terms.MonthlyRent = monthlyRent
		if err := change.add(p, terms, c.FullPeriodStartDate); err != nil {
			return RentChange{}, err
		}
		change.ReplacedIDs = append(change.ReplacedIDs, c.ChargeID)
	}
	if !adjustable {
		return RentChange{}, platform.AtField(ErrNoAdjustableRentPeriod, "fromChargeId")
	}
	if len(change.New) == 0 {
		return RentChange{}, platform.AtField(ErrLeaseRentUnchanged, "monthlyRent")
	}
	return change, nil
}

// RenewRent expects the lease's active rent charges in chronological order.
// Finish the last period on its own terms before applying the renewal terms (LEASE-048).
func RenewRent(charges []RentCharge, rent RoomRent, endDate Date, monthlyRent int) (RentChange, error) {
	if len(charges) == 0 {
		return RentChange{}, platform.New(platform.ErrInvalidRequest)
	}
	last := charges[len(charges)-1]
	if !endDate.midnightUTC().After(last.EndDate.midnightUTC()) {
		return RentChange{}, platform.AtField(ErrRenewalEndNotLater, "endDate")
	}

	start := charges[0].StartDate
	renewal, err := previewRentTerms(start, endDate, rent.Cycle, monthlyRent, []RoomRent{rent})
	if err != nil {
		return RentChange{}, err
	}
	var change RentChange
	for _, c := range charges {
		if c.hasReceipts() {
			change.WithReceipts++
		}
	}
	// A supplement can begin mid-period. Only the full period's start and
	// cycle determine when the next period starts on the lease calendar.
	offset := last.FullPeriodStartDate.monthsSince(start)
	nextOffset := offset + last.Cycle.maxHalfMonths()/2
	fullEnd := start.monthBoundary(nextOffset).AddDate(0, 0, -1)
	if last.EndDate.midnightUTC().After(fullEnd) {
		return RentChange{}, platform.New(platform.ErrInvalidRequest)
	}
	if last.EndDate.midnightUTC().Before(fullEnd) {
		through := endDate
		if endDate.midnightUTC().After(fullEnd) {
			through = dateFromTime(fullEnd)
		}
		if err := change.extendPeriod(charges, offset, through); err != nil {
			return RentChange{}, err
		}
	}
	periods, err := rentPeriodsFrom(start, endDate, renewal, nextOffset)
	if err != nil {
		return RentChange{}, err
	}
	for _, p := range periods {
		if err := change.add(p, renewal, p.StartDate); err != nil {
			return RentChange{}, err
		}
	}
	return change, nil
}

func (change *RentChange) extendPeriod(charges []RentCharge, offset int, through Date) error {
	last := charges[len(charges)-1]
	first := slices.IndexFunc(charges, func(c RentCharge) bool { return c.StartDate == last.FullPeriodStartDate })
	if first < 0 {
		return platform.New(platform.ErrInvalidRequest)
	}
	segments := charges[first:]
	rent := last.terms()
	periods, err := rentPeriodsFrom(charges[0].StartDate, through, rent, offset)
	if err != nil {
		return err
	}
	if len(periods) != 1 || periods[0].StartDate != last.FullPeriodStartDate {
		return platform.New(platform.ErrInvalidRequest)
	}
	p := periods[0]
	from := last.StartDate
	if last.hasReceipts() {
		from = dateFromTime(last.EndDate.midnightUTC().AddDate(0, 0, 1))
	} else {
		change.ReplacedIDs = append(change.ReplacedIDs, last.ChargeID)
		if !last.Supplement {
			return change.add(p, rent, last.FullPeriodStartDate)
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
	return change.add(p, rent, last.FullPeriodStartDate)
}
