package server_test

import (
	"context"
	"fmt"
	"time"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func (sampleLeases) LockLeaseAndReadReceipt(_ context.Context, leaseID, receiptID string) (application.Receipt, bool, error) {
	if leaseID != activeID || receiptID != sampleReceiptID {
		return application.Receipt{}, false, platform.New(domain.ErrReceiptNotFound)
	}
	return application.Receipt{
		ID: receiptID, ChargeID: pendingID, Amount: 9300, Method: "transfer",
		ReceivedDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), HandlerName: "員工",
	}, false, nil
}

func (sampleLeases) InsertReceiptVoid(_ context.Context, _ application.VoidedReceipt, actorID string) (string, error) {
	for _, person := range contractPeople() {
		if person.ID == actorID {
			return person.DisplayName, nil
		}
	}
	return "", fmt.Errorf("unknown void actor %s", actorID)
}
