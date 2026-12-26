package server_test

import (
	"context"

	"stds/backend/internal/leasing/domain"
)

func (s sampleProperties) LockPropertyStatusByID(ctx context.Context, id string) (domain.PropertyStatus, error) {
	item, err := s.LockPropertyByID(ctx, id)
	return item.Status, err
}
