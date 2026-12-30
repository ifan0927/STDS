package server_test

import (
	"context"
	"fmt"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func (sampleLeases) LockLeaseAndReadCharge(_ context.Context, leaseID, chargeID string) (originalAmount, amountDue int, hasReceipts bool, err error) {
	if leaseID != activeID || chargeID != pendingID {
		return 0, 0, false, platform.New(domain.ErrChargeNotFound)
	}
	return 5800, 5800, false, nil
}

func (sampleLeases) InsertChargeAdjustment(_ context.Context, _ application.AdjustedCharge, previousAmount int, actorID string) (string, error) {
	for _, person := range contractPeople() {
		if person.ID == actorID {
			return person.DisplayName, nil
		}
	}
	return "", fmt.Errorf("unknown adjustment actor %s", actorID)
}
