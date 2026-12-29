package domain_test

import (
	"slices"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_032_LeaseBillingMonthsChanged(t *testing.T) {
	start, end := parseRentDate(t, "2026-01-01"), parseRentDate(t, "2026-06-30")
	prices := []domain.RoomRent{rent(domain.Semiannual, 6000, 11)}
	_, err := domain.LeaseRentPeriods(start, end, rent(domain.Semiannual, 5000, 12), prices)
	errs := platform.AsErrors(err)
	if len(errs) != 1 || errs[0].Code.Kind() != platform.KindConflict {
		t.Fatalf("expected a billing conflict, got %v", err)
	}
	if e := errs[0]; e.Field != "billingHalfMonths" || e.Code.ID() != "leasing.lease_billing_months_changed" ||
		e.Code.Message() != "此房間的計費月數已變更，請重新確認租金" {
		t.Errorf("unexpected conflict: %v", e)
	}
}

func TestLEASE_033_LeaseRentPeriods(t *testing.T) {
	start := parseRentDate(t, "2026-01-01")
	prices := []domain.RoomRent{rent(domain.Semiannual, 6000, 11), rent(domain.Monthly, 6500, 2)}
	for _, tc := range []struct {
		name, end string
		terms     domain.RoomRent
	}{
		{"LEASE-033 adjusted rent and partial period", "2026-08-20", rent(domain.Semiannual, 5000, 11)},
		{"LEASE-033 low rent for a full month", "2026-01-31", rent(domain.Monthly, 14, 2)},
		{"LEASE-033 one yuan last period", "2026-02-01", rent(domain.Monthly, 15, 2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			end := parseRentDate(t, tc.end)
			want, err := domain.PreviewRentPeriods(start, end, tc.terms.Cycle, tc.terms.MonthlyRent, prices)
			if err != nil || len(want.Periods) == 0 {
				t.Fatalf("preview = %+v, %v", want, err)
			}
			got, err := domain.LeaseRentPeriods(start, end, tc.terms, prices)
			if err != nil || !slices.Equal(got, want.Periods) {
				t.Errorf("got %+v, %v, want %+v", got, err, want.Periods)
			}
		})
	}
}

func TestLEASE_033_RejectZeroCharge(t *testing.T) {
	start, end := parseRentDate(t, "2026-01-01"), parseRentDate(t, "2026-02-01")
	prices := []domain.RoomRent{rent(domain.Monthly, 6500, 2)}
	preview, err := domain.PreviewRentPeriods(start, end, domain.Monthly, 14, prices)
	if err != nil || len(preview.Periods) != 2 || preview.Periods[1].AmountDue != 0 {
		t.Fatalf("expected zero in preview only, got %+v, %v", preview, err)
	}
	_, err = domain.LeaseRentPeriods(start, end, rent(domain.Monthly, 14, 2), prices)
	errs := platform.AsErrors(err)
	if len(errs) != 1 || errs[0].Code.Kind() != platform.KindInvalid {
		t.Fatalf("expected a validation error, got %v", err)
	}
	wantRoomFieldError(t, errs[0], "monthlyRent", "leasing.lease_due_zero", "月租金太低，有一期的應繳是 0 元，請調整月租金")
}
