package server_test

import (
	"encoding/json"
	"testing"
)

type depositReceipt struct {
	ID                                string
	Amount                            int
	Method, ReceivedDate, HandlerName string
}

func wantReceipt(method string) func(*testing.T, []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		checkReceiptResponse(t, body, leaseDeposit{9300, "2026-01-01"}, depositReceipt{
			Amount: 9300, Method: method, ReceivedDate: "2025-12-31", HandlerName: "員工",
		})
	}
}

func checkReceiptResponse(t *testing.T, body []byte, deposit leaseDeposit, want depositReceipt) (string, string) {
	t.Helper()
	var lease struct {
		ID      string
		Deposit struct {
			Amount, ReceivedAmount *int
			DueDate                string
			Receipts               []depositReceipt
		}
	}
	if err := json.Unmarshal(body, &lease); err != nil {
		t.Fatal(err)
	}
	got := lease.Deposit
	if lease.ID == "" || got.Amount == nil || *got.Amount != deposit.Amount || got.DueDate != deposit.DueDate ||
		got.ReceivedAmount == nil || *got.ReceivedAmount != want.Amount || got.Receipts == nil {
		t.Fatalf("want deposit %+v, received %d and a receipts array, got %s", deposit, want.Amount, body)
	}
	if want.Method == "" {
		if len(got.Receipts) != 0 {
			t.Fatalf("unexpected receipts: %+v", got.Receipts)
		}
		return lease.ID, ""
	}
	if len(got.Receipts) != 1 || got.Receipts[0].ID == "" {
		t.Fatalf("want one receipt with an ID, got %+v", got.Receipts)
	}
	want.ID = got.Receipts[0].ID
	if got.Receipts[0] != want {
		t.Fatalf("receipt = %+v, want %+v", got.Receipts[0], want)
	}
	return lease.ID, want.ID
}
