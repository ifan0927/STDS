package domain_test

import (
	"testing"
	"time"

	"stds/backend/internal/platform/domain"
)

func TestIdempotencyCutoff(t *testing.T) {
	saved := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name    string
		age     time.Duration
		expired bool
	}{
		{"just saved", 0, false},
		{"a moment before 24h", 24*time.Hour - time.Microsecond, false},
		{"exactly 24h", 24 * time.Hour, false},
		{"a moment after 24h", 24*time.Hour + time.Microsecond, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := saved.Before(domain.IdempotencyCutoff(saved.Add(tt.age))); got != tt.expired {
				t.Errorf("expired = %v, want %v", got, tt.expired)
			}
		})
	}
}
