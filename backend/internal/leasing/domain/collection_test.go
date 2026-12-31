package domain_test

import (
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
)

func TestLEASE_043_CollectionState(t *testing.T) {
	for _, now := range []time.Time{
		time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC),
		time.Date(2027, 1, 1, 4, 0, 0, 0, time.UTC),
	} {
		yesterday := domain.Date{Year: 2026, Month: 12, Day: 31}
		today := domain.Date{Year: 2027, Month: 1, Day: 1}
		tomorrow := domain.Date{Year: 2027, Month: 1, Day: 2}
		for _, tc := range []struct {
			due                           domain.Date
			amount, received, outstanding int
			settled                       bool
			status                        string
			days                          int
		}{
			{yesterday, 0, 0, 0, false, "waived", 0},
			{yesterday, 500, 400, 0, true, "settled", 0},
			{yesterday, 500, 500, 0, false, "paid", 0},
			{yesterday, 500, 100, 400, false, "overdue", 1},
			{yesterday, 500, 0, 500, false, "overdue", 1},
			{today, 500, 100, 400, false, "partial", 0},
			{today, 500, 0, 500, false, "due_today", 0},
			{tomorrow, 500, 0, 500, false, "upcoming", 0},
		} {
			status, days := domain.CollectionState(domain.TaipeiDate(now), tc.due, tc.amount, tc.received, tc.outstanding, tc.settled)
			if status != tc.status || days != tc.days {
				t.Errorf("at %v for %+v got %s, %d days", now, tc, status, days)
			}
		}
	}
}
