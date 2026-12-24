package domain

import (
	"testing"

	platform "stds/backend/internal/platform/domain"
)

func TestPropertyNotFoundCode(t *testing.T) {
	if ErrPropertyNotFound.ID() != "leasing.property_not_found" || ErrPropertyNotFound.Kind() != platform.KindNotFound {
		t.Errorf("missing property = %s (kind %v), want leasing.property_not_found (not found)", ErrPropertyNotFound.ID(), ErrPropertyNotFound.Kind())
	}
}
