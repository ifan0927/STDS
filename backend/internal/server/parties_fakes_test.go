package server_test

import (
	"context"

	"stds/backend/internal/leasing/domain"
)

func (sampleParties) CreateParty(context.Context, domain.PartyCategory, string, []string) (string, error) {
	return activeID, nil
}
