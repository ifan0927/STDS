package domain

import "testing"

func TestLEASE_002_CanRename(t *testing.T) {
	for _, tc := range []struct {
		status Status
		want   bool
	}{
		{Active, true},
		{Inactive, false},
		{"unknown", false},
	} {
		if got := tc.status.CanRename(); got != tc.want {
			t.Errorf("%q CanRename() = %t, want %t", tc.status, got, tc.want)
		}
	}
}
