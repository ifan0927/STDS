package domain

import (
	"time"

	platform "stds/backend/internal/platform/domain"
)

var ErrLeaseEndBeforeStart = platform.Define("leasing.lease_end_before_start", platform.KindInvalid, "到期日不可早於起租日")

// Date is a calendar date without a time of day or time zone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

func dateFromTime(t time.Time) Date {
	y, m, d := t.Date()
	return Date{Year: y, Month: m, Day: d}
}

func (d Date) midnightUTC() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// Both periods and months within a partial period use the original lease
// day. Clamp only in the target month so a short month never shifts later dates.
func (d Date) monthBoundary(offset int) time.Time {
	month := d.Month + time.Month(offset)
	last := time.Date(d.Year, month+1, 0, 0, 0, 0, 0, time.UTC)
	return time.Date(d.Year, month, min(d.Day, last.Day()), 0, 0, 0, 0, time.UTC)
}

func (d Date) monthsSince(start Date) int {
	return (d.Year-start.Year)*12 + int(d.Month-start.Month)
}

type RentPeriod struct {
	StartDate Date
	EndDate   Date
	DueDate   Date
	AmountDue int
	Partial   bool
}

func validateRentDates(startDate, endDate Date) platform.Errors {
	start, end := startDate.midnightUTC(), endDate.midnightUTC()
	var errs platform.Errors
	// time.Date normalizes invalid calendar dates into a different month.
	if dateFromTime(start) != startDate {
		errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "startDate"))
	}
	if dateFromTime(end) != endDate {
		errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "endDate"))
	}
	if len(errs) == 0 && end.Before(start) {
		errs = append(errs, platform.AtField(ErrLeaseEndBeforeStart, "endDate"))
	}
	return errs
}

// CalculateRentPeriods returns the rent due for each period of an inclusive
// lease, in chronological order (LEASE-029, LEASE-030).
func CalculateRentPeriods(startDate, endDate Date, rent RoomRent) ([]RentPeriod, error) {
	return rentPeriodsFrom(startDate, endDate, rent, 0)
}

// Start at a later billing boundary without losing the day of the original lease.
func rentPeriodsFrom(startDate, endDate Date, rent RoomRent, offset int) ([]RentPeriod, error) {
	if err := validateRentDates(startDate, endDate).OrNil(); err != nil {
		return nil, err
	}
	if err := ValidateRoomRents([]RoomRent{rent}); err != nil {
		return nil, err
	}
	full, err := AmountDue(rent.MonthlyRent, rent.BillingHalfMonths)
	if err != nil {
		return nil, err
	}

	months := rent.Cycle.maxHalfMonths() / 2
	// Use exclusive boundaries internally, including for the last day of the lease.
	start := startDate.monthBoundary(offset)
	until := endDate.midnightUTC().AddDate(0, 0, 1)
	var periods []RentPeriod
	for ; start.Before(until); offset += months {
		next := startDate.monthBoundary(offset + months)
		amount := full
		partial := next.After(until)
		if partial {
			next = until
			amount = partialRent(startDate, offset, until, rent.MonthlyRent, full)
		}
		first := dateFromTime(start)
		periods = append(periods, RentPeriod{
			StartDate: first,
			EndDate:   dateFromTime(next.AddDate(0, 0, -1)),
			DueDate:   first,
			AmountDue: amount,
			Partial:   partial,
		})
		start = next
	}
	return periods, nil
}

func partialRent(leaseStart Date, offset int, until time.Time, monthly, full int) int {
	first := leaseStart.monthBoundary(offset)
	amount := 0
	for {
		offset++
		next := leaseStart.monthBoundary(offset)
		if next.After(until) {
			days := int(until.Sub(first) / (24 * time.Hour))
			daily := monthly / 30
			if monthly%30 >= 15 {
				daily++
			}
			return min(full, amount+min(monthly, days*daily))
		}
		amount += monthly
		if amount >= full {
			return full
		}
		first = next
	}
}
