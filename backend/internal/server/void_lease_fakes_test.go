package server_test

import (
	"context"
	"fmt"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func (sampleLeases) LockLeaseForVoid(_ context.Context, leaseID string) (bool, error) {
	if leaseID != activeID {
		return false, platform.New(domain.ErrLeaseNotFound)
	}
	return false, nil
}

func (sampleLeases) VoidLeaseAndDepositReceipts(_ context.Context, _ application.LeaseVoid, actorID string) (string, error) {
	for _, person := range contractPeople() {
		if person.ID == actorID {
			return person.DisplayName, nil
		}
	}
	return "", fmt.Errorf("unknown lease void actor %s", actorID)
}
