package domain

import "time"

// StartMonth anchors the regular periods, independently of when a change takes effect.
type MeterCycle struct {
	IntervalMonths int
	StartMonth     time.Month
}

var (
	NoMeterReadings = MeterCycle{}
	MeterMonthly    = MeterCycle{IntervalMonths: 1, StartMonth: time.January}
	MeterOddMonths  = MeterCycle{IntervalMonths: 2, StartMonth: time.February}
	MeterEvenMonths = MeterCycle{IntervalMonths: 2, StartMonth: time.January}
)

type MeterCycleChange struct {
	From  Date // First day of the effective month.
	Cycle MeterCycle
}

type MeterSchedule []MeterCycleChange

type MeterPeriod struct {
	StartDate Date
	EndDate   Date
}

func (p MeterPeriod) readableFrom() Date {
	return dateFromTime(p.EndDate.midnightUTC().AddDate(0, 0, 1))
}

// Equal effective months replace the previous entry in input order.
func (s MeterSchedule) changesAt(date Date) (current, next *MeterCycleChange) {
	for i := range s {
		change := &s[i]
		if date.monthsSince(change.From) >= 0 {
			if current == nil || change.From.monthsSince(current.From) >= 0 {
				current = change
			}
		} else if next == nil || change.From.monthsSince(next.From) <= 0 {
			next = change
		}
	}
	return current, next
}

func (c *MeterCycleChange) periodContaining(date Date, next *MeterCycleChange) (MeterPeriod, bool) {
	if c == nil || c.Cycle.IntervalMonths <= 0 {
		return MeterPeriod{}, false
	}
	// Anchor once in the effective year so intervals continue across years.
	interval := c.Cycle.IntervalMonths
	anchor := Date{Year: c.From.Year, Month: c.Cycle.StartMonth, Day: 1}
	months := date.monthsSince(anchor)
	offset := months % interval
	if offset < 0 {
		offset += interval
	}
	start := anchor.midnightUTC().AddDate(0, months-offset, 0)
	// Compute the regular end before shortening the first period (LEASE-052).
	until := start.AddDate(0, interval, 0)
	if start.Before(c.From.midnightUTC()) {
		start = c.From.midnightUTC()
	}
	if next != nil && until.After(next.From.midnightUTC()) {
		until = next.From.midnightUTC()
	}
	return MeterPeriod{
		StartDate: dateFromTime(start),
		EndDate:   dateFromTime(until.AddDate(0, 0, -1)),
	}, true
}

func (s MeterSchedule) PeriodContaining(date Date) (MeterPeriod, bool) {
	current, next := s.changesAt(date)
	return current.periodContaining(date, next)
}

// NextThreeFrom includes the period starting on first.
func (s MeterSchedule) NextThreeFrom(first Date) []MeterPeriod {
	var periods []MeterPeriod
	for len(periods) < 3 {
		current, next := s.changesAt(first)
		period, ok := current.periodContaining(first, next)
		if !ok {
			if next == nil {
				break
			}
			first = next.From
			continue
		}
		periods = append(periods, period)
		first = period.readableFrom()
	}
	return periods
}

func (s MeterSchedule) LatestFinished(now time.Time) (MeterPeriod, bool) {
	today := TaipeiDate(now)
	date := today
	for {
		current, next := s.changesAt(date)
		if current == nil {
			return MeterPeriod{}, false
		}
		// Step back over the unfinished period or the entire inactive span.
		start := current.From
		if period, ok := current.periodContaining(date, next); ok {
			if period.EndDate.midnightUTC().Before(today.midnightUTC()) {
				return period, true
			}
			start = period.StartDate
		}
		date = dateFromTime(start.midnightUTC().AddDate(0, 0, -1))
	}
}

func (s MeterSchedule) CurrentReadableFrom(now time.Time) (Date, bool) {
	period, ok := s.PeriodContaining(TaipeiDate(now))
	if !ok {
		return Date{}, false
	}
	return period.readableFrom(), true
}
