package server_test

import (
	"context"

	leasing "stds/backend/internal/leasing/application"
)

func (s sampleParties) LockPropertyParties(ctx context.Context, ids []string) (map[string]leasing.Party, error) {
	parties := make(map[string]leasing.Party, len(ids))
	for _, id := range ids {
		party, err := s.PartyByID(ctx, id)
		if err != nil {
			return nil, err
		}
		parties[id] = party
	}
	return parties, nil
}

func (sampleParties) PartyAssigned(context.Context, string) (bool, error) {
	return false, nil
}
