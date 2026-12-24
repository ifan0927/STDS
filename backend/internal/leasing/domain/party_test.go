package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
)

func TestKnownPartyCategories(t *testing.T) {
	for category, want := range map[string]bool{"person": true, "company": true, "": false, "other": false} {
		if domain.PartyCategory(category).Known() != want {
			t.Errorf("PartyCategory(%q).Known() should be %t", category, want)
		}
	}
}
