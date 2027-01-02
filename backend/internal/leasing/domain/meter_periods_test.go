package domain_test

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
)

func meterChange(t *testing.T, from string, cycle domain.MeterCycle) domain.MeterCycleChange {
	t.Helper()
	return domain.MeterCycleChange{From: parseRentDate(t, from+"-01"), Cycle: cycle}
}

func meterPeriod(t *testing.T, start, end string) domain.MeterPeriod {
	t.Helper()
	return domain.MeterPeriod{StartDate: parseRentDate(t, start), EndDate: parseRentDate(t, end)}
}

func checkMeterPeriod(t *testing.T, schedule domain.MeterSchedule, date domain.Date, want domain.MeterPeriod) {
	t.Helper()
	if got, ok := schedule.PeriodContaining(date); !ok || got != want {
		t.Errorf("period containing %v = %+v, %t, want %+v, true", date, got, ok, want)
	}
}

func checkNextThree(t *testing.T, schedule domain.MeterSchedule, want []domain.MeterPeriod) {
	t.Helper()
	first := want[0].StartDate
	if got := schedule.NextThreeFrom(first); !slices.Equal(got, want) {
		t.Errorf("next three from %v = %+v, want %+v", first, got, want)
	}
	for _, period := range want {
		checkMeterPeriod(t, schedule, period.StartDate, period)
		checkMeterPeriod(t, schedule, period.EndDate, period)
	}
}

func TestLEASE_052_MeterCycleSwitches(t *testing.T) {
	for _, tc := range []struct {
		name     string
		schedule domain.MeterSchedule
		previous domain.MeterPeriod
		next     []domain.MeterPeriod
	}{
		{
			"LEASE-052 even to odd in November",
			domain.MeterSchedule{
				meterChange(t, "2026-01", domain.MeterEvenMonths),
				meterChange(t, "2026-11", domain.MeterOddMonths),
			},
			meterPeriod(t, "2026-09-01", "2026-10-31"),
			[]domain.MeterPeriod{
				meterPeriod(t, "2026-11-01", "2026-11-30"),
				meterPeriod(t, "2026-12-01", "2027-01-31"),
				meterPeriod(t, "2027-02-01", "2027-03-31"),
			},
		},
		{
			"LEASE-052 odd to even in December",
			domain.MeterSchedule{
				meterChange(t, "2026-02", domain.MeterOddMonths),
				meterChange(t, "2026-12", domain.MeterEvenMonths),
			},
			meterPeriod(t, "2026-10-01", "2026-11-30"),
			[]domain.MeterPeriod{
				meterPeriod(t, "2026-12-01", "2026-12-31"),
				meterPeriod(t, "2027-01-01", "2027-02-28"),
				meterPeriod(t, "2027-03-01", "2027-04-30"),
			},
		},
		{
			"LEASE-052 monthly to even in December",
			domain.MeterSchedule{
				meterChange(t, "2026-01", domain.MeterMonthly),
				meterChange(t, "2026-12", domain.MeterEvenMonths),
			},
			meterPeriod(t, "2026-10-01", "2026-10-31"),
			[]domain.MeterPeriod{
				meterPeriod(t, "2026-11-01", "2026-11-30"),
				meterPeriod(t, "2026-12-01", "2026-12-31"),
				meterPeriod(t, "2027-01-01", "2027-02-28"),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkMeterPeriod(t, tc.schedule, tc.previous.EndDate, tc.previous)
			checkNextThree(t, tc.schedule, tc.next)
		})
	}
}

func TestLEASE_052_MeterReadingStartsAndStops(t *testing.T) {
	schedule := domain.MeterSchedule{
		meterChange(t, "2025-10", domain.NoMeterReadings),
		meterChange(t, "2026-01", domain.MeterMonthly),
		meterChange(t, "2026-04", domain.MeterOddMonths),
		meterChange(t, "2027-02", domain.NoMeterReadings),
	}
	for _, month := range []string{"2025-10", "2025-12", "2027-02", "2027-09"} {
		if got, ok := schedule.PeriodContaining(parseRentDate(t, month+"-01")); ok {
			t.Errorf("%s: got %+v, want no period", month, got)
		}
	}
	checkNextThree(t, schedule, []domain.MeterPeriod{
		meterPeriod(t, "2026-01-01", "2026-01-31"),
		meterPeriod(t, "2026-02-01", "2026-02-28"),
		meterPeriod(t, "2026-03-01", "2026-03-31"),
	})
	last := meterPeriod(t, "2026-12-01", "2027-01-31")
	checkMeterPeriod(t, schedule, last.EndDate, last)
	if got := schedule.NextThreeFrom(last.StartDate); !slices.Equal(got, []domain.MeterPeriod{last}) {
		t.Errorf("periods from December = %+v, want only %+v", got, last)
	}
}

func TestLEASE_052_LastMeterChangeWins(t *testing.T) {
	schedule := domain.MeterSchedule{
		meterChange(t, "2027-01", domain.MeterMonthly),
		meterChange(t, "2027-11", domain.NoMeterReadings),
		meterChange(t, "2027-11", domain.MeterOddMonths),
		meterChange(t, "2027-11", domain.MeterEvenMonths),
	}
	checkMeterPeriod(t, schedule, parseRentDate(t, "2027-10-15"), meterPeriod(t, "2027-10-01", "2027-10-31"))
	checkNextThree(t, schedule, []domain.MeterPeriod{
		meterPeriod(t, "2027-11-01", "2027-12-31"),
		meterPeriod(t, "2028-01-01", "2028-02-29"),
		meterPeriod(t, "2028-03-01", "2028-04-30"),
	})
}

func TestLEASE_052_MeterIntervals(t *testing.T) {
	for _, tc := range []struct {
		name     string
		interval int
		anchor   time.Month
		date     string
		want     domain.MeterPeriod
	}{
		{"LEASE-052 quarterly from January", 3, time.January, "2026-05-15", meterPeriod(t, "2026-04-01", "2026-06-30")},
		{"LEASE-052 quarterly from March", 3, time.March, "2026-12-15", meterPeriod(t, "2026-12-01", "2027-02-28")},
		{"LEASE-052 half yearly from March", 6, time.March, "2026-11-15", meterPeriod(t, "2026-09-01", "2027-02-28")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cycle := domain.MeterCycle{IntervalMonths: tc.interval, StartMonth: tc.anchor}
			schedule := domain.MeterSchedule{meterChange(t, "2025-01", cycle)}
			checkMeterPeriod(t, schedule, parseRentDate(t, tc.date), tc.want)
		})
	}
}

func TestLEASE_053_MeterReadingsInTaipei(t *testing.T) {
	schedule := domain.MeterSchedule{meterChange(t, "2026-02", domain.MeterOddMonths)}
	autumn := meterPeriod(t, "2026-10-01", "2026-11-30")
	winter := meterPeriod(t, "2026-12-01", "2027-01-31")
	spring := meterPeriod(t, "2027-02-01", "2027-03-31")
	for _, tc := range []struct {
		name, instant     string
		finished, current domain.MeterPeriod
		readableFrom      string
	}{
		{"LEASE-053 Dec 23", "2026-12-23T04:00:00Z", autumn, winter, "2027-02-01"},
		{"LEASE-053 Jan 31 last second", "2027-01-31T15:59:59Z", autumn, winter, "2027-02-01"},
		{"LEASE-053 Feb 1 midnight", "2027-01-31T16:00:00Z", winter, spring, "2027-04-01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.instant)
			if err != nil {
				t.Fatal(err)
			}
			checkMeterPeriod(t, schedule, domain.TaipeiDate(now), tc.current)
			if got, ok := schedule.LatestFinished(now); !ok || got != tc.finished {
				t.Errorf("latest finished = %+v, %t, want %+v, true", got, ok, tc.finished)
			}
			want := parseRentDate(t, tc.readableFrom)
			if got, ok := schedule.CurrentReadableFrom(now); !ok || got != want {
				t.Errorf("current readable from = %v, %t, want %v, true", got, ok, want)
			}
		})
	}
}

func TestLEASE_053_AfterMeterReadingsStop(t *testing.T) {
	schedule := domain.MeterSchedule{
		meterChange(t, "2026-02", domain.MeterOddMonths),
		meterChange(t, "2027-02", domain.NoMeterReadings),
	}
	now := time.Date(2027, time.March, 15, 12, 0, 0, 0, time.FixedZone("Asia/Taipei", 8*60*60))
	want := meterPeriod(t, "2026-12-01", "2027-01-31")
	if got, ok := schedule.LatestFinished(now); !ok || got != want {
		t.Errorf("latest finished = %+v, %t, want %+v, true", got, ok, want)
	}
	if got, ok := schedule.CurrentReadableFrom(now); ok {
		t.Errorf("current readable from = %v, want no current period", got)
	}
}

func TestLEASE_052_MeterPeriodContinuity(t *testing.T) {
	rng := rand.New(rand.NewPCG(52, 53))
	cycles := []domain.MeterCycle{
		domain.NoMeterReadings, domain.MeterMonthly, domain.MeterOddMonths, domain.MeterEvenMonths,
	}
	for trial := range 200 {
		var schedule domain.MeterSchedule
		from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		for range 40 {
			cycle := cycles[rng.IntN(len(cycles))]
			schedule = append(schedule, domain.MeterCycleChange{From: rentDate(from), Cycle: cycle})
			from = from.AddDate(0, 1+rng.IntN(8), 0)
			// A change can only take effect at a period boundary.
			for cycle.IntervalMonths > 0 && int(from.Month()-cycle.StartMonth)%cycle.IntervalMonths != 0 {
				from = from.AddDate(0, 1, 0)
			}
		}
		schedule = append(schedule, domain.MeterCycleChange{From: rentDate(from), Cycle: domain.NoMeterReadings})
		checkMeterContinuity(t, trial, schedule)
	}
}

func checkMeterContinuity(t *testing.T, trial int, schedule domain.MeterSchedule) {
	t.Helper()
	for i, change := range schedule[:len(schedule)-1] {
		first := change.From
		month := time.Date(first.Year, first.Month, 1, 0, 0, 0, 0, time.UTC)
		var previous domain.MeterPeriod
		for rentDate(month) != schedule[i+1].From {
			date := rentDate(month)
			got, ok := schedule.PeriodContaining(date)
			if ok != (change.Cycle != domain.NoMeterReadings) {
				t.Fatalf("trial %d, change %+v, month %v: period present = %t", trial, change, date, ok)
			}
			if ok {
				if date == first || got != previous {
					if got.StartDate != date || (date != first && previous.EndDate != rentDate(month.AddDate(0, 0, -1))) {
						t.Fatalf("trial %d, month %v: gap or overlap between %+v and %+v", trial, date, previous, got)
					}
				}
				previous = got
			}
			month = month.AddDate(0, 1, 0)
		}
		if change.Cycle != domain.NoMeterReadings && previous.EndDate != rentDate(month.AddDate(0, 0, -1)) {
			t.Fatalf("trial %d: last period %+v does not abut change %+v", trial, previous, schedule[i+1])
		}
	}
}
