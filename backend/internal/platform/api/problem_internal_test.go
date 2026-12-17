package api

import (
	"testing"

	"stds/backend/internal/platform/domain"
)

// Every kind of failure has its own HTTP status; none falls through to the
// default 500 by omission.
func TestEveryKindHasAStatus(t *testing.T) {
	for _, k := range domain.Kinds() {
		if _, ok := statusByKind[k]; !ok {
			t.Errorf("kind %d has no HTTP status in statusByKind", k)
		}
	}
	if len(statusByKind) != len(domain.Kinds()) {
		t.Errorf("statusByKind has %d entries for %d kinds", len(statusByKind), len(domain.Kinds()))
	}
}
