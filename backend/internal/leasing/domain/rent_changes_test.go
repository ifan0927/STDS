package domain_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func rentCharges(t *testing.T, start, end string, r domain.RoomRent, paid bool) []domain.RentCharge {
	t.Helper()
	periods, err := domain.CalculateRentPeriods(parseRentDate(t, start), parseRentDate(t, end), r)
	if err != nil {
		t.Fatal(err)
	}
	charges := make([]domain.RentCharge, len(periods))
	for i, p := range periods {
		charges[i] = domain.RentCharge{
			ChargeID: fmt.Sprintf("charge-%d", i+1), RentPeriod: p, MonthlyRent: r.MonthlyRent, OriginalAmount: p.AmountDue,
			Cycle: r.Cycle, BillingHalfMonths: r.BillingHalfMonths, FullPeriodStartDate: p.StartDate,
		}
		if paid {
			charges[i].ReceiptCount = 1
		}
	}
	return charges
}

func checkRentChange(t *testing.T, got domain.RentChange, err error, replaced, kept []string, paid, added int) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.ReplacedIDs, replaced) || !slices.Equal(got.KeptAdjustedIDs, kept) ||
		got.WithReceipts != paid || len(got.New) != added {
		t.Fatalf("got %+v, want replaced %v, kept %v, %d with receipts, %d new", got, replaced, kept, paid, added)
	}
}

func checkNewCharge(t *testing.T, got domain.RentCharge, start, end string, amount int, supplement bool) {
	t.Helper()
	first, last := parseRentDate(t, start), parseRentDate(t, end)
	if got.StartDate != first || got.DueDate != first || got.EndDate != last ||
		got.AmountDue != amount || got.Supplement != supplement {
		t.Errorf("got %+v, want %s to %s due on start, amount %d, supplement=%t", got, start, end, amount, supplement)
	}
}

func checkRentTotal(t *testing.T, old []domain.RentCharge, change domain.RentChange, want int) {
	t.Helper()
	total := 0
	for _, c := range old {
		if !slices.Contains(change.ReplacedIDs, c.ChargeID) {
			total += c.AmountDue
		}
	}
	for _, c := range change.New {
		total += c.AmountDue
	}
	if total != want {
		t.Errorf("total = %d, want %d", total, want)
	}
}

func wantRentChangeError(t *testing.T, err error, field, code, message string) {
	t.Helper()
	errs := platform.AsErrors(err)
	if len(errs) != 1 {
		t.Fatalf("got %v, want only %s", err, code)
	}
	e := errs[0]
	if e.Field != field || e.Code.ID() != code || e.Code.Message() != message {
		t.Errorf("got %v (%s), want %s on %s (%s)", e, e.Code.Message(), code, field, message)
	}
}

func TestLEASE_047_AdjustFromJuly(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	for _, tc := range []struct {
		name              string
		adjusted, prepaid bool
		replaced, kept    []string
		paid, total       int
	}{
		{"LEASE-047 July onwards", false, false,
			[]string{"charge-7", "charge-8", "charge-9", "charge-10", "charge-11", "charge-12"}, nil, 0, 70800},
		{"LEASE-047 August adjusted", true, false,
			[]string{"charge-7", "charge-9", "charge-10", "charge-11", "charge-12"}, []string{"charge-8"}, 0, 69800},
		{"LEASE-047 August adjusted and October prepaid", true, true,
			[]string{"charge-7", "charge-9", "charge-11", "charge-12"}, []string{"charge-8"}, 1, 69600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := rentCharges(t, "2026-01-01", "2026-12-31", r, false)
			for i := range 3 {
				old[i].ReceiptCount = 1
			}
			if tc.adjusted {
				old[7].Adjusted, old[7].AmountDue = true, 5000
			}
			if tc.prepaid {
				old[9].ReceiptCount = 2
			}
			before := slices.Clone(old)
			got, err := domain.AdjustRent(old, "charge-7", 6000)
			checkRentChange(t, got, err, tc.replaced, tc.kept, tc.paid, len(tc.replaced))
			if !slices.Equal(old, before) {
				t.Fatal("adjustment modified the original schedule")
			}
			for i, id := range tc.replaced {
				index := slices.IndexFunc(before, func(c domain.RentCharge) bool { return c.ChargeID == id })
				want := before[index].RentPeriod
				want.AmountDue = 6000
				if got.New[i].RentPeriod != want || got.New[i].Supplement {
					t.Errorf("replacement for %s = %+v, want %+v", id, got.New[i], want)
				}
			}
			checkRentTotal(t, before, got, tc.total)
		})
	}
}

func marchSupplement(t *testing.T) domain.RentCharge {
	t.Helper()
	return domain.RentCharge{
		ChargeID: "balance", Supplement: true, MonthlyRent: 5800, OriginalAmount: 3677,
		Cycle: domain.Monthly, BillingHalfMonths: 2, FullPeriodStartDate: parseRentDate(t, "2026-03-01"),
		RentPeriod: domain.RentPeriod{
			StartDate: parseRentDate(t, "2026-03-12"), DueDate: parseRentDate(t, "2026-03-12"),
			EndDate: parseRentDate(t, "2026-03-31"), AmountDue: 3677, Partial: true,
		},
	}
}

func TestLEASE_047_VoidedReceiptsAndSupplement(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-01", "2026-03-11", r, false)
	old[0].ReceiptCount, old[0].VoidedCount = 2, 2
	old[2].ReceiptCount = 1
	april := rentCharges(t, "2026-04-01", "2026-04-30", r, false)[0]
	april.ChargeID = "april"
	old = append(old, marchSupplement(t), april)
	got, err := domain.AdjustRent(old, "charge-1", 6000)
	checkRentChange(t, got, err, []string{"charge-1", "charge-2", "april"}, nil, 1, 3)
	checkNewCharge(t, got.New[0], "2026-01-01", "2026-01-31", 6000, false)
	checkNewCharge(t, got.New[1], "2026-02-01", "2026-02-28", 6000, false)
	checkNewCharge(t, got.New[2], "2026-04-01", "2026-04-30", 6000, false)
	checkRentTotal(t, old, got, 23800)
}

func TestLEASE_047_VoidedReceiptBeforePaidSupplement(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-01", "2026-03-11", r, false)
	old[2].ReceiptCount = 1
	first, err := domain.RenewRent(old, r, parseRentDate(t, "2026-03-20"), 5800)
	if err != nil || len(first.ReplacedIDs) != 0 || len(first.New) != 1 {
		t.Fatalf("first renewal = %+v, %v, want one supplement", first, err)
	}
	supplement := first.New[0]
	checkNewCharge(t, supplement, "2026-03-12", "2026-03-20", 1737, true)
	supplement.ChargeID, supplement.ReceiptCount = "march-20", 1
	old = append(old, supplement)
	old[2].VoidedCount = 1
	before := slices.Clone(old)

	_, err = domain.AdjustRent(old, "charge-3", 3000)
	wantRentChangeError(t, err, "fromChargeId", "leasing.rent_period_unavailable", "此期別已有收款或已變更，請重新選擇")

	change, err := domain.AdjustRent(old, "charge-2", 3000)
	checkRentChange(t, change, err, []string{"charge-2"}, nil, 1, 1)
	checkNewCharge(t, change.New[0], "2026-02-01", "2026-02-28", 3000, false)
	if !slices.Equal(old[2:], before[2:]) {
		t.Fatalf("March segments changed: got %+v, want %+v", old[2:], before[2:])
	}
	old[1] = change.New[0]
	old[1].ChargeID = "adjusted-february"
	current := rent(domain.Monthly, 3000, 2)
	next, err := domain.RenewRent(old, current, parseRentDate(t, "2026-03-25"), 3000)
	if err != nil || len(next.ReplacedIDs) != 0 || len(next.New) != 1 {
		t.Fatalf("second renewal = %+v, %v, want one supplement", next, err)
	}
	checkNewCharge(t, next.New[0], "2026-03-21", "2026-03-25", 965, true)
}

func TestLEASE_047_UnavailablePeriod(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-01", "2026-03-11", r, true)
	old[1].ReceiptCount, old[1].VoidedCount = 2, 1
	old = append(old, marchSupplement(t))
	for _, id := range []string{"missing", "charge-1", "charge-2", "balance"} {
		t.Run("LEASE-047 "+id, func(t *testing.T) {
			_, err := domain.AdjustRent(old, id, 6000)
			wantRentChangeError(t, err, "fromChargeId", "leasing.rent_period_unavailable", "此期別已有收款或已變更，請重新選擇")
		})
	}
}

func TestLEASE_047_NoPeriodChanges(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-01", "2026-02-28", r, false)
	_, err := domain.AdjustRent(old, "charge-1", 5800)
	wantRentChangeError(t, err, "monthlyRent", "leasing.lease_rent_unchanged", "月租金沒有變更")

	old[0].Adjusted, old[0].AmountDue = true, 5000
	old[1].ReceiptCount = 1
	for _, monthly := range []int{6000, 5800} {
		t.Run(fmt.Sprintf("LEASE-047 no adjustable period at %d", monthly), func(t *testing.T) {
			_, err := domain.AdjustRent(old, "charge-1", monthly)
			wantRentChangeError(t, err, "fromChargeId", "leasing.no_adjustable_rent_period",
				"所選期別之後都已收款或手動調整過，沒有可以調整的期別")
		})
	}
}

func TestLEASE_047_ReplaceWhenOnlyMonthlyRentChanges(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-03-01", "2026-03-11", r, false)
	checkNewCharge(t, old[0], "2026-03-01", "2026-03-11", 2123, false)

	got, err := domain.AdjustRent(old, "charge-1", 5801)
	checkRentChange(t, got, err, []string{"charge-1"}, nil, 0, 1)
	checkNewCharge(t, got.New[0], "2026-03-01", "2026-03-11", 2123, false)
	if got.New[0].MonthlyRent != 5801 {
		t.Errorf("monthly rent = %d, want 5801", got.New[0].MonthlyRent)
	}
}

func TestLEASE_047_AdjustPartialPeriod(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-31", "2026-04-10", r, false)
	got, err := domain.AdjustRent(old, "charge-2", 6000)
	checkRentChange(t, got, err, []string{"charge-2", "charge-3"}, nil, 0, 2)
	checkNewCharge(t, got.New[0], "2026-02-28", "2026-03-30", 6000, false)
	checkNewCharge(t, got.New[1], "2026-03-31", "2026-04-10", 2200, false)
}

func TestLEASE_047_InvalidDue(t *testing.T) {
	r := rent(domain.Quarterly, 5800, 5)
	old := rentCharges(t, "2026-01-01", "2026-04-01", r, false)
	_, err := domain.AdjustRent(old, "charge-1", 5801)
	wantRentChangeError(t, err, "monthlyRent", "leasing.lease_due_not_whole", "每期應繳必須是整數元，請調整月租金")
	_, err = domain.AdjustRent(old, "charge-1", 10)
	wantRentChangeError(t, err, "monthlyRent", "leasing.lease_due_zero", "月租金太低，有一期的應繳是 0 元，請調整月租金")
}

func TestLEASE_048_RenewFullYear(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-01", "2026-12-31", r, false)
	got, err := domain.RenewRent(old, r, parseRentDate(t, "2027-06-30"), 6000)
	checkRentChange(t, got, err, nil, nil, 0, 6)
	for i, last := range []int{31, 28, 31, 30, 31, 30} {
		checkNewCharge(t, got.New[i], fmt.Sprintf("2027-%02d-01", i+1), fmt.Sprintf("2027-%02d-%02d", i+1, last), 6000, false)
	}
	checkRentTotal(t, old, got, 105600)
}

func TestLEASE_048_RenewPartialMarch(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	for _, tc := range []struct {
		name             string
		receipts, voided int
		adjusted         bool
		monthly, total   int
		replaced         []string
		start            string
		amount           int
		supplement       bool
	}{
		{"LEASE-048 paid", 1, 0, false, 5800, 69600, nil, "2026-03-12", 3677, true},
		{"LEASE-048 unpaid", 0, 0, false, 5800, 69600, []string{"charge-3"}, "2026-03-01", 5800, false},
		{"LEASE-048 all voided", 2, 2, false, 5800, 69600, []string{"charge-3"}, "2026-03-01", 5800, false},
		{"LEASE-048 paid discount stays", 1, 0, true, 5800, 69477, nil, "2026-03-12", 3677, true},
		{"LEASE-048 unpaid discount replaced", 0, 0, true, 5800, 69600, []string{"charge-3"}, "2026-03-01", 5800, false},
		{"LEASE-048 increase after supplement", 2, 1, false, 6000, 71400, nil, "2026-03-12", 3677, true},
		{"LEASE-048 increase after merge", 0, 0, false, 6000, 71400, []string{"charge-3"}, "2026-03-01", 5800, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := rentCharges(t, "2026-01-01", "2026-03-11", r, true)
			old[2].ReceiptCount, old[2].VoidedCount = tc.receipts, tc.voided
			if tc.adjusted {
				old[2].Adjusted, old[2].AmountDue = true, 2000
			}
			before := slices.Clone(old)
			got, err := domain.RenewRent(old, r, parseRentDate(t, "2026-12-31"), tc.monthly)
			if err != nil || !slices.Equal(got.ReplacedIDs, tc.replaced) || len(got.New) != 10 || len(got.KeptAdjustedIDs) != 0 {
				t.Fatalf("renewal = %+v, %v, want replaced %v and ten new periods", got, err, tc.replaced)
			}
			if !slices.Equal(old, before) {
				t.Fatal("renewal modified the original schedule")
			}
			if tc.name == "LEASE-048 paid" && got.WithReceipts != 3 {
				t.Errorf("WithReceipts = %d, want 3 paid periods", got.WithReceipts)
			}
			if tc.name == "LEASE-048 all voided" && got.WithReceipts != 2 {
				t.Errorf("WithReceipts = %d, want only January and February", got.WithReceipts)
			}
			checkNewCharge(t, got.New[0], tc.start, "2026-03-31", tc.amount, tc.supplement)
			if !tc.supplement && got.New[0].MonthlyRent != before[2].MonthlyRent {
				t.Errorf("merged March monthly rent = %d, want %d", got.New[0].MonthlyRent, before[2].MonthlyRent)
			}
			for i, last := range []int{30, 31, 30, 31, 31, 30, 31, 30, 31} {
				checkNewCharge(t, got.New[i+1], fmt.Sprintf("2026-%02d-01", i+4),
					fmt.Sprintf("2026-%02d-%02d", i+4, last), tc.monthly, false)
				if got.New[i+1].MonthlyRent != tc.monthly {
					t.Errorf("month %d monthly rent = %d, want %d", i+4, got.New[i+1].MonthlyRent, tc.monthly)
				}
			}
			checkRentTotal(t, before, got, tc.total)
		})
	}
}

func TestLEASE_048_RenewAfterRentDecreaseOnRenewal(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-01", "2026-03-11", r, true)
	first, err := domain.RenewRent(old, r, parseRentDate(t, "2026-03-20"), 3000)
	if err != nil || len(first.ReplacedIDs) != 0 || len(first.New) != 1 {
		t.Fatalf("first renewal = %+v, %v, want one supplement", first, err)
	}
	supplement := first.New[0]
	checkNewCharge(t, supplement, "2026-03-12", "2026-03-20", 1737, true)
	if supplement.MonthlyRent != 5800 {
		t.Errorf("supplement monthly rent = %d, want 5800", supplement.MonthlyRent)
	}
	supplement.ChargeID, supplement.ReceiptCount = "march-20", 1
	checkMarchAfterRentDecrease(t, append(old, supplement))
}

func TestLEASE_048_RenewAfterAdjustingRentBeforePaidPeriod(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	old := rentCharges(t, "2026-01-01", "2026-03-20", r, true)
	old[1].ReceiptCount = 0
	change, err := domain.AdjustRent(old, old[1].ChargeID, 3000)
	checkRentChange(t, change, err, []string{"charge-2"}, nil, 1, 1)
	february := change.New[0]
	checkNewCharge(t, february, "2026-02-01", "2026-02-28", 3000, false)
	if february.MonthlyRent != 3000 {
		t.Errorf("February monthly rent = %d, want 3000", february.MonthlyRent)
	}
	february.ChargeID = "adjusted-february"
	old[1] = february
	checkMarchAfterRentDecrease(t, old)
}

func checkMarchAfterRentDecrease(t *testing.T, charges []domain.RentCharge) {
	t.Helper()
	current := rent(domain.Monthly, 3000, 2)
	got, err := domain.RenewRent(charges, current, parseRentDate(t, "2026-03-25"), 3000)
	if err != nil || len(got.ReplacedIDs) != 0 || len(got.New) != 1 {
		t.Fatalf("renewal = %+v, %v, want one supplement", got, err)
	}
	supplement := got.New[0]
	checkNewCharge(t, supplement, "2026-03-21", "2026-03-25", 965, true)
	if supplement.MonthlyRent != 5800 {
		t.Errorf("supplement monthly rent = %d, want 5800", supplement.MonthlyRent)
	}

	// Collect the supplement and complete March at the original rate.
	supplement.ChargeID, supplement.ReceiptCount = "march-25", 1
	charges = append(charges, supplement)
	last, err := domain.RenewRent(charges, current, parseRentDate(t, "2026-03-31"), 3000)
	if err != nil || len(last.ReplacedIDs) != 0 || len(last.New) != 1 {
		t.Fatalf("month-end renewal = %+v, %v, want one supplement", last, err)
	}
	checkRentTotal(t, charges[2:], last, 5800)
}

func TestLEASE_048_RenewPartialQuarter(t *testing.T) {
	r := rent(domain.Quarterly, 5800, 6)
	old := rentCharges(t, "2026-01-01", "2026-08-20", r, true)
	got, err := domain.RenewRent(old, r, parseRentDate(t, "2026-12-31"), 5800)
	if err != nil || len(got.ReplacedIDs) != 0 || len(got.New) != 2 {
		t.Fatalf("renewal = %+v, %v, want two additional periods", got, err)
	}
	checkNewCharge(t, got.New[0], "2026-08-21", "2026-09-30", 7740, true)
	checkNewCharge(t, got.New[1], "2026-10-01", "2026-12-31", 17400, false)
	checkRentTotal(t, old, got, 69600)
}

func TestLEASE_048_RenewTwiceWithinQuarter(t *testing.T) {
	r := rent(domain.Quarterly, 5800, 6)
	old := rentCharges(t, "2026-07-01", "2026-07-11", r, true)
	first, err := domain.RenewRent(old, r, parseRentDate(t, "2026-08-20"), 5800)
	if err != nil || len(first.ReplacedIDs) != 0 || len(first.New) != 1 {
		t.Fatalf("first renewal = %+v, %v, want one supplement", first, err)
	}
	checkNewCharge(t, first.New[0], "2026-07-12", "2026-08-20", 7537, true)
	checkRentTotal(t, old, first, 9660)

	t.Run("LEASE-048 extend unpaid supplement", func(t *testing.T) {
		unpaid := first.New[0]
		unpaid.ChargeID, unpaid.ReceiptCount, unpaid.OriginalAmount = "second", 0, unpaid.AmountDue
		charges := append(slices.Clone(old), unpaid)
		got, err := domain.RenewRent(charges, r, parseRentDate(t, "2026-09-30"), 5800)
		if err != nil || !slices.Equal(got.ReplacedIDs, []string{unpaid.ChargeID}) || len(got.New) != 1 {
			t.Fatalf("second renewal = %+v, %v, want only %s replaced by one supplement", got, err, unpaid.ChargeID)
		}
		checkNewCharge(t, got.New[0], "2026-07-12", "2026-09-30", 15277, true)
		checkRentTotal(t, charges, got, 17400)
	})

	second := first.New[0]
	second.ChargeID, second.ReceiptCount, second.OriginalAmount = "second", 1, second.AmountDue
	old = append(old, second)
	last, err := domain.RenewRent(old, r, parseRentDate(t, "2026-09-30"), 5800)
	if err != nil || len(last.ReplacedIDs) != 0 || len(last.New) != 1 {
		t.Fatalf("second renewal = %+v, %v, want one supplement", last, err)
	}
	checkNewCharge(t, last.New[0], "2026-08-21", "2026-09-30", 7740, true)
	checkRentTotal(t, old, last, 17400)
}

func TestLEASE_048_ZeroSupplement(t *testing.T) {
	for _, tc := range []struct {
		name             string
		r                domain.RoomRent
		end, from, until string
		total            int
	}{
		{"LEASE-048 monthly cap", rent(domain.Monthly, 5815, 2), "2026-01-30", "2026-01-31", "2026-01-31", 5815},
		{"LEASE-048 annual cap", rent(domain.Annual, 5800, 22), "2026-11-30", "2026-12-01", "2026-12-31", 63800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := rentCharges(t, "2026-01-01", tc.end, tc.r, true)
			got, err := domain.RenewRent(old, tc.r, parseRentDate(t, tc.until), 6000)
			if err != nil || len(got.ReplacedIDs) != 0 || len(got.New) != 1 {
				t.Fatalf("renewal = %+v, %v, want one supplement", got, err)
			}
			checkNewCharge(t, got.New[0], tc.from, tc.until, 0, true)
			checkRentTotal(t, old, got, tc.total)
		})
	}
}

func TestLEASE_048_LeaseStartDay(t *testing.T) {
	r := rent(domain.Monthly, 5800, 2)
	for _, tc := range []struct {
		name, start, end, feb, marchEnd, march, until string
	}{
		{"LEASE-048 January 31", "2026-01-31", "2026-02-27", "2026-02-28", "2026-03-30", "2026-03-31", "2026-04-29"},
		{"LEASE-048 leap year", "2028-01-30", "2028-02-28", "2028-02-29", "2028-03-29", "2028-03-30", "2028-04-29"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := rentCharges(t, tc.start, tc.end, r, false)
			got, err := domain.RenewRent(old, r, parseRentDate(t, tc.until), 6000)
			checkRentChange(t, got, err, nil, nil, 0, 2)
			checkNewCharge(t, got.New[0], tc.feb, tc.marchEnd, 6000, false)
			checkNewCharge(t, got.New[1], tc.march, tc.until, 6000, false)
		})
	}
}

func TestLEASE_048_RenewalDates(t *testing.T) {
	r := rent(domain.Annual, 5800, 24)
	old := rentCharges(t, "2026-01-01", "2026-12-31", r, false)
	for _, end := range []string{"2026-12-30", "2026-12-31"} {
		_, err := domain.RenewRent(old, r, parseRentDate(t, end), 6000)
		wantRentChangeError(t, err, "endDate", "leasing.renewal_end_not_later", "新到期日須晚於目前的到期日")
	}
	got, err := domain.RenewRent(old, r, parseRentDate(t, "2045-12-31"), 6000)
	checkRentChange(t, got, err, nil, nil, 0, 19)
	checkNewCharge(t, got.New[18], "2045-01-01", "2045-12-31", 72000, false)
	_, err = domain.RenewRent(old, r, parseRentDate(t, "2046-01-01"), 6000)
	wantRentChangeError(t, err, "endDate", "leasing.lease_too_long", "租期最長 20 年")
}

func TestLEASE_048_InvalidDue(t *testing.T) {
	r := rent(domain.Quarterly, 5800, 5)
	old := rentCharges(t, "2026-01-01", "2026-03-31", r, true)
	_, err := domain.RenewRent(old, r, parseRentDate(t, "2026-06-30"), 5801)
	wantRentChangeError(t, err, "monthlyRent", "leasing.lease_due_not_whole", "每期應繳必須是整數元，請調整月租金")
	_, err = domain.RenewRent(old, r, parseRentDate(t, "2026-07-01"), 10)
	wantRentChangeError(t, err, "monthlyRent", "leasing.lease_due_zero", "月租金太低，有一期的應繳是 0 元，請調整月租金")
}

func TestLEASE_047_AdjustAcrossCalendar(t *testing.T) {
	for _, r := range changeRents() {
		for _, start := range changeStarts() {
			for _, days := range []int{1, 27, 30, 31, 59, 91, 183, 365, 397, 731} {
				end := start.AddDate(0, 0, days-1)
				old := rentCharges(t, start.Format(time.DateOnly), end.Format(time.DateOnly), r, false)
				newRent := r
				newRent.MonthlyRent = 6000
				want, err := domain.CalculateRentPeriods(rentDate(start), rentDate(end), newRent)
				if err != nil {
					t.Fatal(err)
				}
				for _, paid := range []bool{false, true} {
					if paid {
						for i := range old {
							old[i].ReceiptCount = 1
						}
					}
					before := slices.Clone(old)
					got, err := domain.AdjustRent(old, old[0].ChargeID, 6000)
					if !slices.Equal(old, before) {
						t.Fatalf("%s %v through %v: adjusted in place", r.Cycle, start, end)
					}
					if paid {
						wantRentChangeError(t, err, "fromChargeId", "leasing.rent_period_unavailable", "此期別已有收款或已變更，請重新選擇")
						continue
					}
					var ids []string
					for _, c := range old {
						ids = append(ids, c.ChargeID)
					}
					checkRentChange(t, got, err, ids, nil, 0, len(want))
					for i, p := range want {
						if got.New[i].RentPeriod != p || got.New[i].Supplement {
							t.Fatalf("%s %v through %v: replacement %d = %+v, want %+v", r.Cycle, start, end, i, got.New[i], p)
						}
					}
				}
			}
		}
	}
}

func changeRents() []domain.RoomRent {
	return []domain.RoomRent{
		rent(domain.Monthly, 5800, 2), rent(domain.Quarterly, 5800, 5),
		rent(domain.Semiannual, 5800, 11), rent(domain.Annual, 5800, 22),
	}
}

func changeStarts() []time.Time {
	var starts []time.Time
	for _, year := range []int{2026, 2028} {
		for _, day := range []int{1, 15, 28, 29, 30, 31} {
			starts = append(starts, time.Date(year, time.January, day, 0, 0, 0, 0, time.UTC))
		}
	}
	return starts
}

func TestLEASE_048_RenewAcrossCalendar(t *testing.T) {
	for _, r := range changeRents() {
		for _, start := range changeStarts() {
			for _, days := range []int{1, 27, 30, 31, 59, 91, 183, 365, 397, 731} {
				end := start.AddDate(0, 0, days-1)
				for _, paid := range []bool{false, true} {
					old := rentCharges(t, start.Format(time.DateOnly), end.Format(time.DateOnly), r, paid)
					for _, extra := range []int{1, 11, 31, 93, 367, 740} {
						until := end.AddDate(0, 0, extra)
						checkRenewedSchedule(t, old, r, until, paid)
					}
				}
			}
		}
	}
}

func checkRenewedSchedule(t *testing.T, old []domain.RentCharge, r domain.RoomRent, until time.Time, paid bool) {
	t.Helper()
	before := slices.Clone(old)
	last := before[len(before)-1]
	label := fmt.Sprintf("%s %v to %v, renew through %v, paid=%t", r.Cycle, before[0].StartDate, last.EndDate, rentDate(until), paid)
	got, err := domain.RenewRent(old, r, rentDate(until), 6000)
	if err != nil || len(got.New) == 0 {
		t.Fatalf("%s: got %+v, %v", label, got, err)
	}
	if !slices.Equal(before, old) {
		t.Fatalf("%s: renewal changed the original charges", label)
	}
	kept := before
	if !paid && last.Partial {
		if !slices.Equal(got.ReplacedIDs, []string{last.ChargeID}) {
			t.Fatalf("%s: replaced %v, want only %s", label, got.ReplacedIDs, last.ChargeID)
		}
		kept = before[:len(before)-1]
	} else if len(got.ReplacedIDs) != 0 {
		t.Fatalf("%s: unexpectedly replaced %v", label, got.ReplacedIDs)
	}
	schedule := slices.Concat(kept, got.New)
	next := old[0].StartDate
	for i, c := range schedule {
		end := time.Date(c.EndDate.Year, c.EndDate.Month, c.EndDate.Day, 0, 0, 0, 0, time.UTC)
		start := time.Date(next.Year, next.Month, next.Day, 0, 0, 0, 0, time.UTC)
		if c.StartDate != next || c.DueDate != next || c.EndDate != rentDate(end) || end.Before(start) {
			t.Fatalf("%s: period %d = %+v, want a nonempty period starting and due on %v", label, i, c, next)
		}
		next = rentDate(end.AddDate(0, 0, 1))
	}
	if end := schedule[len(schedule)-1].EndDate; end != rentDate(until) {
		t.Fatalf("%s: ended on %v", label, end)
	}
}
