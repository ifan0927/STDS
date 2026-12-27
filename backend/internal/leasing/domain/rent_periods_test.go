package domain_test

import (
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func rentDate(d time.Time) domain.Date {
	return domain.Date{Year: d.Year(), Month: d.Month(), Day: d.Day()}
}

func parseRentDate(t *testing.T, s string) domain.Date {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return rentDate(d)
}

type expectedPeriod struct {
	start, end string
	amount     int
}

func checkRentPeriods(t *testing.T, start, end string, r domain.RoomRent, want []expectedPeriod, total int) {
	t.Helper()
	got, err := domain.CalculateRentPeriods(parseRentDate(t, start), parseRentDate(t, end), r)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d periods, want %d: %+v", len(got), len(want), got)
	}
	sum := 0
	for i, p := range got {
		first := parseRentDate(t, want[i].start)
		last := parseRentDate(t, want[i].end)
		if p.StartDate != first || p.EndDate != last || p.DueDate != first || p.AmountDue != want[i].amount {
			t.Errorf("period %d: got %+v, want %s to %s, due %s, amount %d",
				i+1, p, want[i].start, want[i].end, want[i].start, want[i].amount)
		}
		sum += p.AmountDue
	}
	if sum != total {
		t.Errorf("total = %d, want %d", sum, total)
	}
}

func TestLEASE_029_RentPeriods(t *testing.T) {
	year := []expectedPeriod{
		{"2026-01-01", "2026-01-31", 5800},
		{"2026-02-01", "2026-02-28", 5800},
		{"2026-03-01", "2026-03-31", 5800},
		{"2026-04-01", "2026-04-30", 5800},
		{"2026-05-01", "2026-05-31", 5800},
		{"2026-06-01", "2026-06-30", 5800},
		{"2026-07-01", "2026-07-31", 5800},
		{"2026-08-01", "2026-08-31", 5800},
		{"2026-09-01", "2026-09-30", 5800},
		{"2026-10-01", "2026-10-31", 5800},
		{"2026-11-01", "2026-11-30", 5800},
		{"2026-12-01", "2026-12-31", 5800},
	}
	for _, tc := range []struct {
		name       string
		rent       domain.RoomRent
		start, end string
		periods    []expectedPeriod
		total      int
	}{
		{
			"LEASE-029 01 calendar year", rent(domain.Monthly, 5800, 2),
			"2026-01-01", "2026-12-31", year, 69600,
		},
		{
			"LEASE-029 02 mid-month start", rent(domain.Monthly, 5800, 2),
			"2026-03-15", "2026-06-14", []expectedPeriod{
				{"2026-03-15", "2026-04-14", 5800},
				{"2026-04-15", "2026-05-14", 5800},
				{"2026-05-15", "2026-06-14", 5800},
			}, 17400,
		},
		{
			"LEASE-029 03 return to the 31st", rent(domain.Monthly, 5800, 2),
			"2026-01-31", "2026-05-30", []expectedPeriod{
				{"2026-01-31", "2026-02-27", 5800},
				{"2026-02-28", "2026-03-30", 5800},
				{"2026-03-31", "2026-04-29", 5800},
				{"2026-04-30", "2026-05-30", 5800},
			}, 23200,
		},
		{
			"LEASE-029 04 leap February", rent(domain.Monthly, 5800, 2),
			"2028-01-30", "2028-04-29", []expectedPeriod{
				{"2028-01-30", "2028-02-28", 5800},
				{"2028-02-29", "2028-03-29", 5800},
				{"2028-03-30", "2028-04-29", 5800},
			}, 17400,
		},
		{
			"LEASE-030 05 partial March", rent(domain.Monthly, 5800, 2),
			"2026-01-01", "2026-03-11", []expectedPeriod{
				{"2026-01-01", "2026-01-31", 5800},
				{"2026-02-01", "2026-02-28", 5800},
				{"2026-03-01", "2026-03-11", 2123},
			}, 13723,
		},
		{
			"LEASE-030 06 partial quarter", rent(domain.Quarterly, 5800, 6),
			"2026-01-01", "2026-08-20", []expectedPeriod{
				{"2026-01-01", "2026-03-31", 17400},
				{"2026-04-01", "2026-06-30", 17400},
				{"2026-07-01", "2026-08-20", 9660},
			}, 44460,
		},
		{
			"LEASE-030 07 no discount on four months", rent(domain.Semiannual, 5000, 11),
			"2026-01-01", "2026-10-31", []expectedPeriod{
				{"2026-01-01", "2026-06-30", 27500},
				{"2026-07-01", "2026-10-31", 20000},
			}, 47500,
		},
		{
			"LEASE-030 08 annual cap", rent(domain.Annual, 5000, 22),
			"2026-01-01", "2027-12-20", []expectedPeriod{
				{"2026-01-01", "2026-12-31", 55000},
				{"2027-01-01", "2027-12-20", 55000},
			}, 110000,
		},
		{
			"LEASE-021 09 ten and a half billing months", rent(domain.Annual, 5000, 21),
			"2026-03-01", "2027-02-28", []expectedPeriod{
				{"2026-03-01", "2027-02-28", 52500},
			}, 52500,
		},
		{
			"LEASE-030 10 ten inclusive days", rent(domain.Monthly, 5800, 2),
			"2026-05-10", "2026-05-19", []expectedPeriod{
				{"2026-05-10", "2026-05-19", 1930},
			}, 1930,
		},
		{
			"LEASE-030 11 year plus one day", rent(domain.Monthly, 5800, 2),
			"2026-01-01", "2027-01-01", append(year, expectedPeriod{"2027-01-01", "2027-01-01", 193}), 69793,
		},
		{
			"LEASE-030 12 thirty days capped at monthly rent", rent(domain.Monthly, 5815, 2),
			"2026-01-01", "2026-01-30", []expectedPeriod{
				{"2026-01-01", "2026-01-30", 5815},
			}, 5815,
		},
		{
			"LEASE-029 13 quarter across February", rent(domain.Quarterly, 5800, 6),
			"2025-11-30", "2026-08-29", []expectedPeriod{
				{"2025-11-30", "2026-02-27", 17400},
				{"2026-02-28", "2026-05-29", 17400},
				{"2026-05-30", "2026-08-29", 17400},
			}, 52200,
		},
		{
			"LEASE-030 14 partial month after February clamp", rent(domain.Monthly, 5800, 2),
			"2026-01-31", "2026-03-15", []expectedPeriod{
				{"2026-01-31", "2026-02-27", 5800},
				{"2026-02-28", "2026-03-15", 3088},
			}, 8888,
		},
		{
			"LEASE-030 15 round half up before multiplying", rent(domain.Monthly, 5805, 2),
			"2026-06-01", "2026-06-03", []expectedPeriod{
				{"2026-06-01", "2026-06-03", 582},
			}, 582,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkRentPeriods(t, tc.start, tc.end, tc.rent, tc.periods, tc.total)
		})
	}
}

func TestLEASE_030_PartialQuarterKeepsLeaseStartDay(t *testing.T) {
	// LEASE-029 also anchors months within a partial period to the 31st.
	// Apr 30 through May 30 is one full month. May 31 through Jun 28 adds 29 * 193.
	checkRentPeriods(t, "2026-01-31", "2026-06-28", rent(domain.Quarterly, 5800, 6), []expectedPeriod{
		{"2026-01-31", "2026-04-29", 17400},
		{"2026-04-30", "2026-06-28", 11397},
	}, 28797)
}

func TestLEASE_030_DailyChargeCappedBelowQuarterlyLimit(t *testing.T) {
	// The quarter's cap alone would still allow 5815 + 30 * 194.
	checkRentPeriods(t, "2026-02-01", "2026-03-30", rent(domain.Quarterly, 5815, 6), []expectedPeriod{
		{"2026-02-01", "2026-03-30", 11630},
	}, 11630)
}

func TestLEASE_029_EndBeforeStart(t *testing.T) {
	_, err := domain.CalculateRentPeriods(parseRentDate(t, "2026-03-01"), parseRentDate(t, "2026-02-28"),
		rent(domain.Monthly, 5800, 2))
	errs := platform.AsErrors(err)
	if len(errs) != 1 {
		t.Fatalf("got %v, want one error", err)
	}
	wantRoomFieldError(t, errs[0], "endDate", "leasing.lease_end_before_start", "到期日不可早於起租日")
}

func TestLEASE_020_InvalidPeriodRent(t *testing.T) {
	start := parseRentDate(t, "2026-01-01")
	end := parseRentDate(t, "2026-01-02")
	for _, tc := range []struct {
		name string
		rent domain.RoomRent
		want platform.Code
	}{
		{"LEASE-020 unknown cycle", rent("weekly", 5800, 2), platform.ErrInvalidRequest},
		{"LEASE-020 zero rent", rent(domain.Monthly, 0, 2), domain.ErrRoomRentAmountNotPositive},
		{"LEASE-020 negative rent", rent(domain.Monthly, -1, 2), domain.ErrRoomRentAmountNotPositive},
		{"LEASE-020 zero months", rent(domain.Monthly, 5800, 0), domain.ErrRoomRentMonthsOutOfRange},
		{"LEASE-020 negative months", rent(domain.Monthly, 5800, -1), domain.ErrRoomRentMonthsOutOfRange},
		{"LEASE-020 over one month", rent(domain.Monthly, 5800, 3), domain.ErrRoomRentMonthsOutOfRange},
		{"LEASE-020 over three months", rent(domain.Quarterly, 5800, 7), domain.ErrRoomRentMonthsOutOfRange},
		{"LEASE-020 over six months", rent(domain.Semiannual, 5800, 13), domain.ErrRoomRentMonthsOutOfRange},
		{"LEASE-020 over twelve months", rent(domain.Annual, 5800, 25), domain.ErrRoomRentMonthsOutOfRange},
		{"LEASE-021 fractional full amount", rent(domain.Annual, 5801, 21), domain.ErrRoomRentDueNotWhole},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.CalculateRentPeriods(start, end, tc.rent)
			errs := platform.AsErrors(err)
			if len(errs) != 1 || errs[0].Code != tc.want {
				t.Errorf("got %v, want only %s", err, tc.want.ID())
			}
		})
	}
}

// Look up the target month's last day before choosing the lease day.
func periodBoundary(start time.Time, months int) time.Time {
	last := time.Date(start.Year(), start.Month()+time.Month(months)+1, 0, 0, 0, 0, 0, time.UTC)
	return last.AddDate(0, 0, min(0, start.Day()-last.Day()))
}

func TestLEASE_030_RentPeriodsAcrossCalendar(t *testing.T) {
	first := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(2029, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		rent   domain.RoomRent
		months int
	}{
		{rent(domain.Monthly, 5800, 2), 1},
		{rent(domain.Quarterly, 5800, 5), 3},
		{rent(domain.Semiannual, 5000, 11), 6},
		{rent(domain.Annual, 5000, 21), 12},
	} {
		full := tc.rent.MonthlyRent * tc.rent.BillingHalfMonths / 2
		for start := first; !start.After(last); start = start.AddDate(0, 0, 1) {
			next := periodBoundary(start, tc.months)
			for _, end := range [...]time.Time{
				start, start.AddDate(0, 0, 1), start.AddDate(0, 0, 6), start.AddDate(0, 0, 14),
				start.AddDate(0, 0, 25),
				// The end is inclusive: one day short, exactly full, one day over.
				next.AddDate(0, 0, -2), next.AddDate(0, 0, -1), next,
				start.AddDate(0, 0, 399), start.AddDate(0, 0, 731), start.AddDate(0, 0, 1095),
			} {
				checkPeriodSequence(t, start, end, tc.rent, tc.months, full)
			}
		}
	}
}

func checkPeriodSequence(t *testing.T, start, end time.Time, r domain.RoomRent, months, full int) {
	t.Helper()
	got, err := domain.CalculateRentPeriods(rentDate(start), rentDate(end), r)
	if err != nil || len(got) == 0 {
		t.Fatalf("%s %v to %v: got %d periods, error %v", r.Cycle, start, end, len(got), err)
	}
	first := start
	for i, p := range got {
		next := periodBoundary(start, (i+1)*months)
		complete := next.AddDate(0, 0, -1)
		last := complete
		if end.Before(complete) {
			last = end
		}
		if first.After(end) || p.StartDate != rentDate(first) || p.DueDate != p.StartDate || p.EndDate != rentDate(last) {
			t.Fatalf("%s %v to %v, period %d: got %+v, want %v to %v due on start",
				r.Cycle, start, end, i+1, p, first, last)
		}
		if last.Equal(complete) && p.AmountDue != full {
			t.Fatalf("%s %v to %v, full period %d: got %d, want %d", r.Cycle, start, end, i+1, p.AmountDue, full)
		}
		if last.Before(complete) && p.AmountDue > full {
			t.Fatalf("%s %v to %v, partial period %d: got %d, limit %d", r.Cycle, start, end, i+1, p.AmountDue, full)
		}
		first = last.AddDate(0, 0, 1)
	}
	if got[len(got)-1].EndDate != rentDate(end) {
		t.Fatalf("%s %v to %v: final period ends on %+v", r.Cycle, start, end, got[len(got)-1].EndDate)
	}
}
