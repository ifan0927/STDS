package domain

import "testing"

func TestProbe(t *testing.T) {
	if Probe() {
		t.Fatal("zero value must be invalid")
	}
}
