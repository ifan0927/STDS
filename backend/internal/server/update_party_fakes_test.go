package server_test

import (
	"context"

	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
)

func (sampleParties) PartyByID(_ context.Context, id string) (leasing.Party, error) {
	return leasing.Party{ID: id, Category: domain.Company, Name: "三和", Phones: []string{"02-2345-6789"}}, nil
}

func (s sampleParties) LockPartyByID(ctx context.Context, id string) (leasing.Party, error) {
	return s.PartyByID(ctx, id)
}

func (sampleParties) UpdateParty(context.Context, leasing.Party) error {
	return nil
}
