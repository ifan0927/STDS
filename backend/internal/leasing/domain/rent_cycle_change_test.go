package domain_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
)

func cyclePrices() []domain.RoomRent {
	return []domain.RoomRent{
		rent(domain.Monthly, 6200, 2), rent(domain.Quarterly, 6200, 6),
		rent(domain.Semiannual, 6200, 11), rent(domain.Annual, 6200, 22),
	}
}

func monthlyYear(t *testing.T) []domain.RentCharge {
	t.Helper()
	old := rentCharges(t, "2026-01-01", "2026-12-31", rent(domain.Monthly, 5800, 2), false)
	for i := range 3 {
		old[i].ReceiptCount = 1
	}
	return old
}

func requireCycleChange(t *testing.T, old []domain.RentCharge, from int, want domain.RoomRent, adjusted ...string) domain.RentChange {
	t.Helper()
	before := slices.Clone(old)
	got, err := domain.ChangeRentCycle(old, old[from].ChargeID, want.Cycle, want.MonthlyRent, cyclePrices())
	if err != nil {
		t.Fatalf("from %+v to %+v: %v", before[from], want, err)
	}
	if !slices.Equal(old, before) {
		t.Fatal("cycle change modified the original schedule")
	}
	var ids []string
	for _, c := range before[from:] {
		ids = append(ids, c.ChargeID)
	}
	if !slices.Equal(got.ReplacedIDs, ids) || !slices.Equal(got.ReplacedAdjustedIDs, adjusted) || len(got.KeptAdjustedIDs) != 0 {
		t.Fatalf("got %+v, want replaced %v including adjusted %v", got, ids, adjusted)
	}
	if len(got.New) == 0 || got.New[0].StartDate != before[from].StartDate || got.New[len(got.New)-1].EndDate != before[len(before)-1].EndDate {
		t.Fatalf("want replacement from %v through %v, got %+v", before[from].StartDate, before[len(before)-1].EndDate, got.New)
	}
	for _, c := range got.New {
		if c.Cycle != want.Cycle || c.MonthlyRent != want.MonthlyRent || c.BillingHalfMonths != want.BillingHalfMonths ||
			c.FullPeriodStartDate != c.StartDate || c.DueDate != c.StartDate || c.Supplement || c.Adjusted ||
			c.AmountDue <= 0 || c.OriginalAmount != c.AmountDue || c.ReceiptCount != 0 || c.VoidedCount != 0 {
			t.Fatalf("got %+v, want a fresh rent charge with terms %+v", c, want)
		}
	}
	return got
}

func checkCyclePeriods(t *testing.T, got domain.RentChange, want ...expectedPeriod) {
	t.Helper()
	if len(got.New) != len(want) {
		t.Fatalf("got %+v, want %d new periods", got.New, len(want))
	}
	for i, p := range want {
		checkNewCharge(t, got.New[i], p.start, p.end, p.amount, false)
	}
}

func TestLEASE_050_QuarterlyFromApril(t *testing.T) {
	for _, tc := range []struct {
		name       string
		waiveApril bool
		mayAmount  int
		adjusted   []string
	}{
		{"LEASE-050 unpaid", false, 5800, nil},
		{"LEASE-050 May adjusted to 5000", false, 5000, []string{"charge-5"}},
		{"LEASE-050 May waived", false, 0, []string{"charge-5"}},
		{"LEASE-050 April waived and May adjusted", true, 5000, []string{"charge-4", "charge-5"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := monthlyYear(t)
			if tc.mayAmount != old[4].AmountDue {
				old[4].Adjusted, old[4].AmountDue = true, tc.mayAmount
			}
			if tc.waiveApril {
				old[3].Adjusted, old[3].AmountDue = true, 0
			}
			got := requireCycleChange(t, old, 3, rent(domain.Quarterly, 5800, 6), tc.adjusted...)
			checkCyclePeriods(t, got,
				expectedPeriod{"2026-04-01", "2026-06-30", 17400},
				expectedPeriod{"2026-07-01", "2026-09-30", 17400},
				expectedPeriod{"2026-10-01", "2026-12-31", 17400})
			if total := got.TotalAmount(old); total != 69600 {
				t.Errorf("total = %d, want 69600", total)
			}
		})
	}
}

func wantCycleUnavailable(t *testing.T, old []domain.RentCharge, id string) {
	t.Helper()
	_, err := domain.ChangeRentCycle(old, id, domain.Quarterly, 5800, cyclePrices())
	wantRentChangeError(t, err, "fromChargeId", "leasing.rent_period_unavailable", "此期別已有收款或已變更，請重新選擇")
}

func TestLEASE_050_JuneReceiptBlocksEarlierStarts(t *testing.T) {
	for _, tc := range []struct {
		state    string
		payments []int
		voided   int
		settled  bool
	}{
		{"paid", []int{5800}, 0, false},
		{"partial", []int{1000}, 1, false},
		{"settled", []int{3000, 2000}, 0, true},
	} {
		t.Run("LEASE-050 "+tc.state, func(t *testing.T) {
			old := monthlyYear(t)
			old[4].Adjusted, old[4].AmountDue = true, 5000
			june := &old[5]
			received := 0
			for _, amount := range tc.payments {
				received += amount
			}
			outstanding := june.AmountDue - received
			if tc.settled {
				outstanding = 0
			}
			state, _ := domain.CollectionState(old[3].DueDate, june.DueDate, june.AmountDue, received, outstanding, tc.settled)
			if state != tc.state {
				t.Fatalf("June fixture is %s, want %s", state, tc.state)
			}
			// The rent schedule projects every active receipt to a count, regardless of settlement.
			june.ReceiptCount, june.VoidedCount = len(tc.payments)+tc.voided, tc.voided
			for _, id := range []string{"charge-4", "charge-5", "charge-6"} {
				wantCycleUnavailable(t, old, id)
			}
			got := requireCycleChange(t, old, 6, rent(domain.Quarterly, 5800, 6))
			checkCyclePeriods(t, got,
				expectedPeriod{"2026-07-01", "2026-09-30", 17400},
				expectedPeriod{"2026-10-01", "2026-12-31", 17400})
			checkRentTotal(t, old, got, 68800)
		})
	}
}

func TestLEASE_050_AllReceiptsVoided(t *testing.T) {
	old := monthlyYear(t)
	old[3].ReceiptCount, old[3].VoidedCount = 1, 1
	old[5].ReceiptCount, old[5].VoidedCount = 2, 2
	got := requireCycleChange(t, old, 3, rent(domain.Quarterly, 6000, 6))
	checkCyclePeriods(t, got,
		expectedPeriod{"2026-04-01", "2026-06-30", 18000},
		expectedPeriod{"2026-07-01", "2026-09-30", 18000},
		expectedPeriod{"2026-10-01", "2026-12-31", 18000})
}

func TestLEASE_050_SplitPeriod(t *testing.T) {
	monthly := rent(domain.Monthly, 5800, 2)
	first := rentCharges(t, "2026-01-01", "2026-03-11", monthly, false)
	first[2].ReceiptCount = 1
	old := joinRentCharges(append(first, marchSupplement(t)), rentCharges(t, "2026-04-01", "2026-05-31", monthly, false))
	wantCycleUnavailable(t, old, "charge-3")

	// Voiding the original receipt leaves two unpaid segments in March.
	old[2].VoidedCount = 1
	wantCycleUnavailable(t, old, "charge-4")
	quarterly := rent(domain.Quarterly, 5800, 6)
	got := requireCycleChange(t, old, 2, quarterly)
	checkCyclePeriods(t, got, expectedPeriod{"2026-03-01", "2026-05-31", 17400})
	earlier := requireCycleChange(t, old, 1, quarterly)
	checkCyclePeriods(t, earlier,
		expectedPeriod{"2026-02-01", "2026-04-30", 17400},
		expectedPeriod{"2026-05-01", "2026-05-31", 5800})

	old[3].ReceiptCount = 1
	wantCycleUnavailable(t, old, "charge-2")
	wantCycleUnavailable(t, old, "charge-3")
	later := requireCycleChange(t, old, 4, quarterly)
	checkCyclePeriods(t, later, expectedPeriod{"2026-04-01", "2026-05-31", 11600})
}

func TestLEASE_050_SameAmountDifferentCycle(t *testing.T) {
	// The calculation also accepts an expired lease, with no current-date cutoff.
	old := rentCharges(t, "2020-01-01", "2020-12-31", rent(domain.Monthly, 5800, 2), false)
	got := requireCycleChange(t, old, 11, rent(domain.Quarterly, 5800, 6))
	checkCyclePeriods(t, got, expectedPeriod{"2020-12-01", "2020-12-31", 5800})
	if !got.New[0].Partial {
		t.Error("December alone is a partial quarter")
	}
}

func TestLEASE_050_ShortLastQuarter(t *testing.T) {
	for _, tc := range []struct {
		end    string
		amount int
	}{
		{"2026-12-31", 5800},
		{"2026-12-11", 2123},
	} {
		t.Run("LEASE-030 through "+tc.end, func(t *testing.T) {
			old := rentCharges(t, "2026-01-01", tc.end, rent(domain.Monthly, 5800, 2), false)
			got := requireCycleChange(t, old, 2, rent(domain.Quarterly, 5800, 6))
			checkCyclePeriods(t, got,
				expectedPeriod{"2026-03-01", "2026-05-31", 17400},
				expectedPeriod{"2026-06-01", "2026-08-31", 17400},
				expectedPeriod{"2026-09-01", "2026-11-30", 17400},
				expectedPeriod{"2026-12-01", tc.end, tc.amount})
			if !got.New[3].Partial {
				t.Error("last quarter should be partial")
			}
		})
	}
}

func TestLEASE_050_DiscountedHalfYear(t *testing.T) {
	got := requireCycleChange(t, monthlyYear(t), 6, rent(domain.Semiannual, 5800, 11))
	checkCyclePeriods(t, got, expectedPeriod{"2026-07-01", "2026-12-31", 31900})
}

func TestLEASE_050_QuarterlyFromFebruaryEnd(t *testing.T) {
	old := rentCharges(t, "2026-01-31", "2027-01-30", rent(domain.Monthly, 5800, 2), false)
	got := requireCycleChange(t, old, 1, rent(domain.Quarterly, 5800, 6))
	checkCyclePeriods(t, got,
		expectedPeriod{"2026-02-28", "2026-05-30", 17400},
		expectedPeriod{"2026-05-31", "2026-08-30", 17400},
		expectedPeriod{"2026-08-31", "2026-11-29", 17400},
		expectedPeriod{"2026-11-30", "2027-01-30", 11600})
}

func TestLEASE_050_ChangeBackToMonthly(t *testing.T) {
	old := monthlyYear(t)
	first := requireCycleChange(t, old, 3, rent(domain.Quarterly, 5800, 6))
	checkCyclePeriods(t, first,
		expectedPeriod{"2026-04-01", "2026-06-30", 17400},
		expectedPeriod{"2026-07-01", "2026-09-30", 17400},
		expectedPeriod{"2026-10-01", "2026-12-31", 17400})
	current := joinRentCharges(old[:3], first.New)
	second := requireCycleChange(t, current, 4, rent(domain.Monthly, 6000, 2))
	checkCyclePeriods(t, second,
		expectedPeriod{"2026-07-01", "2026-07-31", 6000},
		expectedPeriod{"2026-08-01", "2026-08-31", 6000},
		expectedPeriod{"2026-09-01", "2026-09-30", 6000},
		expectedPeriod{"2026-10-01", "2026-10-31", 6000},
		expectedPeriod{"2026-11-01", "2026-11-30", 6000},
		expectedPeriod{"2026-12-01", "2026-12-31", 6000})
	checkRentTotal(t, current, second, 70800)

	// Compare against the selected quarter even though the tail is now monthly.
	mixed := joinRentCharges(current[:4], second.New)
	_, err := domain.ChangeRentCycle(mixed, "charge-4", domain.Quarterly, 6000, cyclePrices())
	wantRentChangeError(t, err, "cycle", "leasing.lease_cycle_unchanged", "繳法沒有變更")
}

func TestLEASE_050_InvalidCycleChange(t *testing.T) {
	old := monthlyYear(t)
	wantCycleUnavailable(t, old, "missing")
	_, err := domain.ChangeRentCycle(old, "charge-4", domain.Monthly, 5800, cyclePrices())
	wantRentChangeError(t, err, "cycle", "leasing.lease_cycle_unchanged", "繳法沒有變更")

	prices := []domain.RoomRent{rent(domain.Monthly, 5800, 2)}
	_, err = domain.ChangeRentCycle(old, "charge-4", domain.Quarterly, 5800, prices)
	wantRentChangeError(t, err, "cycle", "leasing.lease_cycle_not_priced", "此房間沒有這個繳法的定價，請重新選擇")

	_, err = domain.ChangeRentCycle(old, "charge-7", domain.Semiannual, 5801, cyclePrices())
	wantRentChangeError(t, err, "monthlyRent", "leasing.lease_due_not_whole", "每期應繳必須是整數元，請調整月租金")

	// A full quarter costs 30, but the single day in May rounds to zero.
	short := rentCharges(t, "2026-01-01", "2026-05-01", rent(domain.Monthly, 5800, 2), false)
	_, err = domain.ChangeRentCycle(short, "charge-2", domain.Quarterly, 10, cyclePrices())
	wantRentChangeError(t, err, "monthlyRent", "leasing.lease_due_zero", "月租金太低，有一期的應繳是 0 元，請調整月租金")
}

func TestLEASE_050_EveryCycleAndStart(t *testing.T) {
	for _, before := range changeRents() {
		for _, after := range cyclePrices() {
			if before.Cycle == after.Cycle {
				continue
			}
			t.Run(fmt.Sprintf("LEASE-029 %s to %s", before.Cycle, after.Cycle), func(t *testing.T) {
				for _, start := range changeStarts() {
					for _, days := range []int{1, 31, 91, 183, 365, 397, 731} {
						end := start.AddDate(0, 0, days-1)
						old := rentCharges(t, start.Format(time.DateOnly), end.Format(time.DateOnly), before, false)
						for i := range old {
							got := requireCycleChange(t, old, i, after)
							checkCycleCalendar(t, start, end, old[:i], got.New)
						}
					}
				}
			})
		}
	}
}

func checkCycleCalendar(t *testing.T, start, end time.Time, kept, added []domain.RentCharge) {
	t.Helper()
	months := map[domain.RentCycle]int{
		domain.Monthly: 1, domain.Quarterly: 3, domain.Semiannual: 6, domain.Annual: 12,
	}
	offset := 0
	next := start
	for _, c := range slices.Concat(kept, added) {
		offset += months[c.Cycle]
		fullEnd := periodBoundary(start, offset).AddDate(0, 0, -1)
		last := fullEnd
		if last.After(end) {
			last = end
		}
		if last.Before(next) || c.StartDate != rentDate(next) || c.DueDate != c.StartDate ||
			c.EndDate != rentDate(last) || c.Partial != fullEnd.After(end) {
			t.Fatalf("%v to %v, change at %v: got %+v, want %v through %v", start, end, added[0].StartDate, c, next, last)
		}
		next = last.AddDate(0, 0, 1)
	}
	if !next.Equal(end.AddDate(0, 0, 1)) {
		t.Fatalf("%v, change at %v: coverage ends on %v, want %v", start, added[0].StartDate, next.AddDate(0, 0, -1), end)
	}
}
