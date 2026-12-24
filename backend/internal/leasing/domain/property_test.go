package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
)

func TestKnownPropertyStatuses(t *testing.T) {
	for status, want := range map[string]bool{"managed": true, "ended": true, "": false, "active": false} {
		if domain.PropertyStatus(status).Known() != want {
			t.Errorf("PropertyStatus(%q).Known() should be %t", status, want)
		}
	}
}
