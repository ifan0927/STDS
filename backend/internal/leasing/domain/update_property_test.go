package domain

import "testing"

func TestLEASE_012_ContactAfterLandlordChanges(t *testing.T) {
	// Once the contact becomes the landlord, a later change must not
	// bring back the original contact as a separate assignment.
	contact := SeparateContactID("a", "b")
	if contact != "b" {
		t.Fatalf("initial separate contact = %q, want b", contact)
	}
	for _, landlord := range []string{"b", "c"} {
		contact = SeparateContactID(landlord, contact)
		if contact != "" {
			t.Fatalf("landlord %s: separate contact = %q, want none", landlord, contact)
		}
	}
}
