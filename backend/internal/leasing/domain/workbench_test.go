package domain_test

import (
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
)

func TestLEASE_037_TaipeiLeaseState(t *testing.T) {
	start := domain.Date{Year: 2027, Month: time.January, Day: 1}
	end := domain.Date{Year: 2027, Month: time.January, Day: 31}
	for _, tc := range []struct {
		instant string
		status  domain.LeaseStatus
		days    int
	}{
		{"2026-12-31T15:59:59Z", "upcoming", 31},
		{"2026-12-31T16:00:00Z", "active", 30},
		{"2027-01-31T15:59:59Z", "active", 0},
		{"2027-01-31T16:00:00Z", "expired", -1},
	} {
		now, err := time.Parse(time.RFC3339, tc.instant)
		if err != nil {
			t.Fatal(err)
		}
		status, days := domain.LeaseState(domain.TaipeiDate(now), start, end)
		if status != tc.status || days != tc.days {
			t.Errorf("%s: got %s, %d days, want %s, %d days", tc.instant, status, days, tc.status, tc.days)
		}
	}
}
