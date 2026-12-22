package domain

import "testing"

func TestKnown(t *testing.T) {
	for _, category := range []Category{Room, Public} {
		for _, status := range []Status{Active, Inactive} {
			if !Known(category, status) {
				t.Errorf("rejected %s %s", category, status)
			}
		}
	}
	if Known("other", Active) || Known(Room, "deleted") {
		t.Error("accepted unknown category or status")
	}
}
