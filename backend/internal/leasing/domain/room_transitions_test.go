package domain

import "testing"

func TestLEASE_024_RoomTransitions(t *testing.T) {
	// Check the same transition predicate that properties expose, even before
	// RoomStatus implements it.
	type transitions interface {
		CanTransitionTo(RoomStatus) bool
	}
	for _, from := range []RoomStatus{Rentable, RoomInactive} {
		current, ok := any(from).(transitions)
		if !ok {
			t.Fatal("RoomStatus has no CanTransitionTo predicate")
		}
		for _, to := range []RoomStatus{Rentable, RoomInactive} {
			if got := current.CanTransitionTo(to); got != (from != to) {
				t.Errorf("%s -> %s allowed = %t, want %t", from, to, got, from != to)
			}
		}
	}
}
