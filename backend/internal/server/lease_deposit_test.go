package server_test

import (
	"encoding/json"
	"testing"
)

type leaseDeposit struct {
	Amount  int
	DueDate string
}

func leaseWithDeposit(amount any) contractRequest {
	return monthlyLease(activeID).requestWithDeposit(asStaff, "lease", map[string]any{"amount": amount})
}

func wantDeposit(amount int) func(*testing.T, []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var got struct{ Deposit leaseDeposit }
		want := leaseDeposit{Amount: amount, DueDate: monthlyLease(activeID).StartDate}
		if err := json.Unmarshal(body, &got); err != nil || got.Deposit != want {
			t.Errorf("deposit in %s, %v, want %+v", body, err, want)
		}
	}
}
