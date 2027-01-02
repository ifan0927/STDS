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

func (s MeterSchedule) PeriodContaining(date Date) (MeterPeriod, bool) {
	return MeterPeriod{}, false
}

// NextThreeFrom includes the period starting on first.
func (s MeterSchedule) NextThreeFrom(first Date) []MeterPeriod {
	return nil
}

func (s MeterSchedule) LatestFinished(now time.Time) (MeterPeriod, bool) {
	return MeterPeriod{}, false
}

func (s MeterSchedule) CurrentReadableFrom(now time.Time) (Date, bool) {
	return Date{}, false
}
