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
}

func createReceipts(lease, key, method, date string, items ...receiptItem) contractRequest {
	body, _ := json.Marshal(map[string]any{"method": method, "receivedDate": date, "items": items})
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
