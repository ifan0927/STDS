package domain_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
)

func joinRentCharges(first, second []domain.RentCharge) []domain.RentCharge {
	charges := slices.Concat(first, second)
	for i := range charges {
		charges[i].ChargeID = fmt.Sprintf("charge-%d", i+1)
	}
	return charges
}

func checkChargeTerms(t *testing.T, c domain.RentCharge, r domain.RoomRent, fullStart string) {
	t.Helper()
	if c.Cycle != r.Cycle || c.BillingHalfMonths != r.BillingHalfMonths || c.MonthlyRent != r.MonthlyRent ||
		c.FullPeriodStartDate != parseRentDate(t, fullStart) {
		t.Errorf("charge = %+v, want terms %+v and full period starting %s", c, r, fullStart)
	}
}

func TestLEASE_047_AdjustQuarterlyThenMonthly(t *testing.T) {
	old := joinRentCharges(
		rentCharges(t, "2026-01-01", "2026-03-31", rent(domain.Quarterly, 5800, 6), false),
		rentCharges(t, "2026-04-01", "2026-04-30", rent(domain.Monthly, 5800, 2), false),
	)
	got, err := domain.AdjustRent(old, "charge-1", 6000)
	checkRentChange(t, got, err, []string{"charge-1", "charge-2"}, nil, 0, 2)
	checkNewCharge(t, got.New[0], "2026-01-01", "2026-03-31", 18000, false)
	checkChargeTerms(t, got.New[0], rent(domain.Quarterly, 6000, 6), "2026-01-01")
	checkNewCharge(t, got.New[1], "2026-04-01", "2026-04-30", 6000, false)
	checkChargeTerms(t, got.New[1], rent(domain.Monthly, 6000, 2), "2026-04-01")
}

func TestLEASE_047_AdjustMonthlyThenSemiannual(t *testing.T) {
	old := joinRentCharges(
		rentCharges(t, "2026-01-01", "2026-06-30", rent(domain.Monthly, 5800, 2), false),
		rentCharges(t, "2026-07-01", "2026-12-31", rent(domain.Semiannual, 5800, 11), false),
	)
	got, err := domain.AdjustRent(old, "charge-5", 6000)
	checkRentChange(t, got, err, []string{"charge-5", "charge-6", "charge-7"}, nil, 0, 3)
	checkNewCharge(t, got.New[0], "2026-05-01", "2026-05-31", 6000, false)
	checkChargeTerms(t, got.New[0], rent(domain.Monthly, 6000, 2), "2026-05-01")
	checkNewCharge(t, got.New[1], "2026-06-01", "2026-06-30", 6000, false)
	checkChargeTerms(t, got.New[1], rent(domain.Monthly, 6000, 2), "2026-06-01")
	checkNewCharge(t, got.New[2], "2026-07-01", "2026-12-31", 33000, false)
	checkChargeTerms(t, got.New[2], rent(domain.Semiannual, 6000, 11), "2026-07-01")
}

func TestLEASE_047_RejectFractionalDueInLaterQuarter(t *testing.T) {
	old := joinRentCharges(
		rentCharges(t, "2026-01-01", "2026-01-31", rent(domain.Monthly, 5800, 2), false),
		rentCharges(t, "2026-02-01", "2026-04-30", rent(domain.Quarterly, 5800, 5), false),
	)
	_, err := domain.AdjustRent(old, "charge-1", 5801)
	wantRentChangeError(t, err, "monthlyRent", "leasing.lease_due_not_whole", "每期應繳必須是整數元，請調整月租金")
}

func TestLEASE_048_CompleteMonthlyPeriodBeforeQuarterlyRenewal(t *testing.T) {
	monthly := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-01", "2026-03-20", monthly, false)
	current := rent(domain.Quarterly, 5800, 6)
	got, err := domain.RenewRent(old, current, parseRentDate(t, "2026-06-30"), 6000)
	checkRentChange(t, got, err, []string{"charge-3"}, nil, 0, 2)
	checkNewCharge(t, got.New[0], "2026-03-01", "2026-03-31", 5800, false)
	checkChargeTerms(t, got.New[0], monthly, "2026-03-01")
	checkNewCharge(t, got.New[1], "2026-04-01", "2026-06-30", 18000, false)
	checkChargeTerms(t, got.New[1], rent(domain.Quarterly, 6000, 6), "2026-04-01")
	if got.New[0].Partial || got.New[1].Partial {
		t.Errorf("want a full month and a full quarter, got %+v", got.New)
	}
}

func TestLEASE_048_RenewQuarterlyFromMarch(t *testing.T) {
	quarterly := rent(domain.Quarterly, 5800, 6)
	for _, tc := range []struct {
		name     string
		paid     bool
		replaced []string
		receipts int
		start    string
		amount   int
	}{
		{"LEASE-048 merge unpaid December", false, []string{"charge-6"}, 2, "2026-12-01", 17400},
		{"LEASE-048 supplement paid December", true, nil, 3, "2027-01-01", 11600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := joinRentCharges(
				rentCharges(t, "2026-01-01", "2026-02-28", rent(domain.Monthly, 5800, 2), true),
				rentCharges(t, "2026-03-01", "2026-12-31", quarterly, false),
			)
			if tc.paid {
				old[5].ReceiptCount = 1
			}
			got, err := domain.RenewRent(old, quarterly, parseRentDate(t, "2027-12-31"), 6000)
			checkRentChange(t, got, err, tc.replaced, nil, tc.receipts, 5)
			checkNewCharge(t, got.New[0], tc.start, "2027-02-28", tc.amount, tc.paid)
			checkChargeTerms(t, got.New[0], quarterly, "2026-12-01")
			for i, p := range []expectedPeriod{
				{"2027-03-01", "2027-05-31", 18000},
				{"2027-06-01", "2027-08-31", 18000},
				{"2027-09-01", "2027-11-30", 18000},
				{"2027-12-01", "2027-12-31", 6000},
			} {
				checkNewCharge(t, got.New[i+1], p.start, p.end, p.amount, false)
				checkChargeTerms(t, got.New[i+1], rent(domain.Quarterly, 6000, 6), p.start)
			}
		})
	}
}

func TestLEASE_029_QuarterlyFromThirdPeriodOnThe31st(t *testing.T) {
	quarterly := rent(domain.Quarterly, 5800, 6)
	months := rentCharges(t, "2026-01-31", "2026-03-30", rent(domain.Monthly, 5800, 2), true)
	old := joinRentCharges(months, rentCharges(t, "2026-03-31", "2026-04-29", quarterly, false))
	first, err := domain.RenewRent(old, quarterly, parseRentDate(t, "2026-12-30"), 5800)
	checkRentChange(t, first, err, []string{"charge-3"}, nil, 2, 3)
	checkNewCharge(t, first.New[0], "2026-03-31", "2026-06-29", 17400, false)
	checkNewCharge(t, first.New[1], "2026-06-30", "2026-09-29", 17400, false)
	checkNewCharge(t, first.New[2], "2026-09-30", "2026-12-30", 17400, false)

	got, err := domain.RenewRent(joinRentCharges(months, first.New), quarterly, parseRentDate(t, "2027-03-30"), 6000)
	checkRentChange(t, got, err, nil, nil, 2, 1)
	checkNewCharge(t, got.New[0], "2026-12-31", "2027-03-30", 18000, false)
	checkChargeTerms(t, got.New[0], rent(domain.Quarterly, 6000, 6), "2026-12-31")
}

// Group monthly periods from the original lease calendar so even a switch
// on a short month's last day preserves the lease day. No renewal is used
// to build either the input or the full-length comparison schedule.
func mixedSchedule(t *testing.T, start, end time.Time, before, after domain.RoomRent) []domain.RentCharge {
	t.Helper()
	months := map[domain.RentCycle]int{
		domain.Monthly: 1, domain.Quarterly: 3, domain.Semiannual: 6, domain.Annual: 12,
	}
	firstEnd := periodBoundary(start, months[before.Cycle]).AddDate(0, 0, -1)
	first := rentCharges(t, start.Format(time.DateOnly), firstEnd.Format(time.DateOnly), before, true)
	calendar := rentCharges(t, start.Format(time.DateOnly), end.Format(time.DateOnly), rent(domain.Monthly, after.MonthlyRent, 2), false)
	var rest []domain.RentCharge
	size := months[after.Cycle]
	for group := range slices.Chunk(calendar[months[before.Cycle]:], size) {
		c := group[0]
		last := group[len(group)-1]
		c.EndDate = last.EndDate
		c.Partial = len(group) < size || last.Partial
		c.Cycle, c.BillingHalfMonths = after.Cycle, after.BillingHalfMonths
		sum := 0
		for _, month := range group {
			sum += month.AmountDue
		}
		c.AmountDue = min(sum, after.MonthlyRent*after.BillingHalfMonths/2)
		c.OriginalAmount = c.AmountDue
		rest = append(rest, c)
	}
	return joinRentCharges(first, rest)
}

func TestLEASE_048_RenewAcrossCycleChanges(t *testing.T) {
	for _, before := range changeRents() {
		for _, after := range changeRents() {
			if before.Cycle == after.Cycle {
				continue
			}
			t.Run(fmt.Sprintf("LEASE-048 %s to %s", before.Cycle, after.Cycle), func(t *testing.T) {
				for _, start := range changeStarts() {
					for _, days := range []int{367, 397, 456, 548, 730, 731} {
						end := start.AddDate(0, 0, days-1)
						old := mixedSchedule(t, start, end, before, after)
						for _, extra := range []int{1, 31, 93, 367, 740} {
							until := end.AddDate(0, 0, extra)
							direct := mixedSchedule(t, start, until, before, after)
							for _, paid := range []bool{false, true} {
								charges := slices.Clone(old)
								if paid {
									charges[len(charges)-1].ReceiptCount = 1
								}
								checkMixedRenewal(t, charges, after, start, until, direct)
							}
						}
					}
				}
			})
		}
	}
}

func checkMixedRenewal(t *testing.T, old []domain.RentCharge, current domain.RoomRent, start, until time.Time, direct []domain.RentCharge) {
	t.Helper()
	last := old[len(old)-1]
	label := fmt.Sprintf("%v to %v through %v, last charge %+v", start, last.EndDate, until, last)
	got, err := domain.RenewRent(slices.Clone(old), current, rentDate(until), current.MonthlyRent)
	if err != nil {
		t.Fatalf("%s: renewal failed: %v", label, err)
	}
	next := start
	total := 0
	kept := slices.DeleteFunc(old, func(c domain.RentCharge) bool {
		return slices.Contains(got.ReplacedIDs, c.ChargeID)
	})
	for _, c := range slices.Concat(kept, got.New) {
		end := time.Date(c.EndDate.Year, c.EndDate.Month, c.EndDate.Day, 0, 0, 0, 0, time.UTC)
		if c.StartDate != rentDate(next) || c.DueDate != c.StartDate || c.EndDate != rentDate(end) || end.Before(next) {
			t.Fatalf("%s: got %+v, want nonempty period starting and due on %v", label, c, next)
		}
		next = end.AddDate(0, 0, 1)
		total += c.AmountDue
	}
	if !next.Equal(until.AddDate(0, 0, 1)) {
		t.Fatalf("%s: coverage ends on %v, want through %v", label, next.AddDate(0, 0, -1), until)
	}
	want := 0
	for _, c := range direct {
		want += c.AmountDue
	}
	if total != want {
		t.Fatalf("%s: renewal total = %d, full-length lease total = %d", label, total, want)
	}
}

func TestLEASE_048_CompleteDiscountedQuarterBeforeMonthlyRenewal(t *testing.T) {
	quarterly := rent(domain.Quarterly, 5800, 5)
	current := rent(domain.Monthly, 6100, 2)
	for _, tc := range []struct {
		name     string
		paid     bool
		replaced []string
		receipts int
		start    string
		amount   int
	}{
		{"LEASE-048 merge unpaid quarter", false, []string{"charge-1"}, 0, "2026-01-01", 14500},
		{"LEASE-048 supplement paid January", true, nil, 1, "2026-02-01", 8700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := rentCharges(t, "2026-01-01", "2026-01-31", quarterly, tc.paid)
			got, err := domain.RenewRent(old, current, parseRentDate(t, "2026-05-31"), 6000)
			checkRentChange(t, got, err, tc.replaced, nil, tc.receipts, 3)
			checkNewCharge(t, got.New[0], tc.start, "2026-03-31", tc.amount, tc.paid)
			checkChargeTerms(t, got.New[0], quarterly, "2026-01-01")
			checkNewCharge(t, got.New[1], "2026-04-01", "2026-04-30", 6000, false)
			checkNewCharge(t, got.New[2], "2026-05-01", "2026-05-31", 6000, false)
			monthly := rent(domain.Monthly, 6000, 2)
			checkChargeTerms(t, got.New[1], monthly, "2026-04-01")
			checkChargeTerms(t, got.New[2], monthly, "2026-05-01")
			checkRentTotal(t, old, got, 26500)
		})
	}
}
