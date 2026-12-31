package server_test

import (
	"context"
	"encoding/json"
	"time"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

type receiptItem struct {
	ChargeID string `json:"chargeId"`
	Amount   int    `json:"amount"`
	Settle   bool   `json:"settle,omitempty"`
}

func createReceipts(lease, key, method, date string, items ...receiptItem) contractRequest {
	return receiptRequest(lease, key, method, date, false, items...)
}

func receiptRequest(lease, key, method, date string, confirmDuplicate bool, items ...receiptItem) contractRequest {
	input := map[string]any{"method": method, "receivedDate": date, "items": items}
	if confirmDuplicate {
		input["confirmDuplicate"] = true
	}
	body, _ := json.Marshal(input)
	return contractRequest{method: "POST", path: "/leases/" + lease + "/receipts", actor: asStaff,
		idempotencyKey: key, body: string(body)}
}

func (sampleLeases) LockLeaseAndReadOutstanding(_ context.Context, leaseID string) (map[string]int, error) {
	if leaseID != activeID {
		return nil, platform.New(domain.ErrLeaseNotFound)
	}
	return map[string]int{pendingID: 5800}, nil
}

func (sampleLeases) InsertReceipt(context.Context, application.Receipt, string, time.Time) (string, error) {
	return sampleReceiptID, nil
}

func (sampleLeases) RecordedReceiptAmounts(_ context.Context, leaseID string, date time.Time, method string) (map[int]bool, error) {
	if leaseID == activeID && date.Format(time.DateOnly) == "2025-12-31" && method == "cash" {
		return map[int]bool{5000: true}, nil
	}
	return nil, nil
}
