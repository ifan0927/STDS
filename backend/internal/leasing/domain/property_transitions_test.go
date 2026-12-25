package domain

import "testing"

func TestLEASE_013_PropertyTransitions(t *testing.T) {
	// Check the same transition predicate that facilities expose, even before
	// PropertyStatus implements it.
	type transitions interface {
		CanTransitionTo(PropertyStatus) bool
	}
	for _, from := range []PropertyStatus{Managed, Ended} {
		current, ok := any(from).(transitions)
		if !ok {
			t.Fatal("PropertyStatus has no CanTransitionTo predicate")
		}
		for _, to := range []PropertyStatus{Managed, Ended} {
			if got := current.CanTransitionTo(to); got != (from != to) {
				t.Errorf("%s -> %s allowed = %t, want %t", from, to, got, from != to)
			}
		}
	}
}
