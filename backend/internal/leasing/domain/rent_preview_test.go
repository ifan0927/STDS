package domain_test

import (
	"slices"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_032_RentPreviewErrors(t *testing.T) {
	type fieldError struct {
		field, code, message string
		kind                 platform.Kind
	}
	before := fieldError{"endDate", "leasing.lease_end_before_start", "到期日不可早於起租日", platform.KindInvalid}
	tooLong := fieldError{"endDate", "leasing.lease_too_long", "租期最長 20 年", platform.KindInvalid}
	unpriced := fieldError{"cycle", "leasing.lease_cycle_not_priced", "此房間沒有這個繳法的定價，請重新選擇", platform.KindConflict}
	fraction := fieldError{"monthlyRent", "leasing.lease_due_not_whole", "每期應繳必須是整數元，請調整月租金", platform.KindInvalid}
	rents := []domain.RoomRent{rent(domain.Annual, 6000, 21)}
	for _, tc := range []struct {
		name, end string
		cycle     domain.RentCycle
		monthly   int
		want      []fieldError
	}{
		{"LEASE-032 end before start", "2025-12-31", domain.Annual, 5000, []fieldError{before}},
		{"LEASE-032 too long", "2046-01-01", domain.Annual, 5000, []fieldError{tooLong}},
		{"LEASE-032 unpriced cycle", "2026-12-31", domain.Monthly, 5000, []fieldError{unpriced}},
		{"LEASE-032 fractional due", "2026-12-31", domain.Annual, 5001, []fieldError{fraction}},
		{"LEASE-032 both fields", "2025-12-31", domain.Annual, 5001, []fieldError{before, fraction}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.PreviewRentPeriods(parseRentDate(t, "2026-01-01"), parseRentDate(t, tc.end), tc.cycle, tc.monthly, rents)
			var got []fieldError
			for _, e := range platform.AsErrors(err) {
				got = append(got, fieldError{e.Field, e.Code.ID(), e.Code.Message(), e.Code.Kind()})
			}
			if len(got) != len(tc.want) {
				t.Fatalf("errors = %v, want %v", err, tc.want)
			}
			for _, want := range tc.want {
				if !slices.Contains(got, want) {
					t.Errorf("missing %v in %v", want, got)
				}
			}
		})
	}
}

func TestLEASE_032_TwentyYearLimit(t *testing.T) {
	for _, tc := range []struct{ start, last, over string }{
		{"2026-01-01", "2045-12-31", "2046-01-01"},
		{"2028-02-29", "2048-02-28", "2048-02-29"},
	} {
		t.Run(tc.start, func(t *testing.T) {
			start, last := parseRentDate(t, tc.start), parseRentDate(t, tc.last)
			rents := []domain.RoomRent{rent(domain.Annual, 6000, 21)}
			got, err := domain.PreviewRentPeriods(start, last, domain.Annual, 5000, rents)
			if err != nil || len(got.Periods) != 20 || got.Periods[19].EndDate != last {
				t.Errorf("through %s: got %d periods, %v, want 20 through the last day", tc.last, len(got.Periods), err)
			}
			_, err = domain.PreviewRentPeriods(start, parseRentDate(t, tc.over), domain.Annual, 5000, rents)
			errs := platform.AsErrors(err)
			if len(errs) != 1 {
				t.Fatalf("through %s: got %v, want one error", tc.over, err)
			}
			wantRoomFieldError(t, errs[0], "endDate", "leasing.lease_too_long", "租期最長 20 年")
		})
	}
}

func TestLEASE_032_RentPreviewAmounts(t *testing.T) {
	rents := []domain.RoomRent{rent(domain.Annual, 6000, 22), rent(domain.Monthly, 6500, 2)}
	for _, tc := range []struct {
		name, end              string
		cycle                  domain.RentCycle
		monthly, halves, total int
		amounts                []int
	}{
		{"LEASE-032 monthly", "2026-03-11", domain.Monthly, 5800, 2, 13723, []int{5800, 5800, 2123}},
		{"LEASE-032 annual", "2027-12-20", domain.Annual, 5000, 22, 110000, []int{55000, 55000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start, end := parseRentDate(t, "2026-01-01"), parseRentDate(t, tc.end)
			got, err := domain.PreviewRentPeriods(start, end, tc.cycle, tc.monthly, rents)
			if err != nil || got.BillingHalfMonths != tc.halves || got.TotalAmount != tc.total || len(got.Periods) != len(tc.amounts) {
				t.Fatalf("preview = %+v, %v, want %+v", got, err, tc)
			}
			periods, err := domain.CalculateRentPeriods(start, end, rent(tc.cycle, tc.monthly, tc.halves))
			if err != nil || len(periods) != len(got.Periods) {
				t.Fatalf("CalculateRentPeriods = %v, %v, preview = %v", periods, err, got.Periods)
			}
			for i, p := range got.Periods {
				want := periods[i]
				if p.StartDate != want.StartDate || p.EndDate != want.EndDate || p.DueDate != want.DueDate || p.AmountDue != want.AmountDue {
					t.Errorf("period %d = %+v, CalculateRentPeriods returned %+v", i+1, p, want)
				}
				partial := i == len(tc.amounts)-1
				if p.AmountDue != tc.amounts[i] || p.Partial != partial {
					t.Errorf("period %d = %+v, want %d, partial=%t", i+1, p, tc.amounts[i], partial)
				}
			}
		})
	}
}
