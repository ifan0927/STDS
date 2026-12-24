package server_test

import (
	"context"

	leasing "stds/backend/internal/leasing/application"
)

func (s sampleProperties) InsertProperty(ctx context.Context, in leasing.NewProperty) (string, error) {
	return s.CreateProperty(ctx, in.Name, in.Address, in.LandlordID)
}
