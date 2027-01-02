package server_test

import (
	"context"
	"time"

	"stds/backend/internal/leasing/application"
)

func (s sampleLeases) LockLeaseForRentAdjustment(ctx context.Context, id string) error {
	_, err := s.LockLeaseForVoid(ctx, id)
	return err
}

func (sampleLeases) SaveRentAdjustment(context.Context, application.RentAdjustmentInput, application.LeasePreview, string, time.Time) error {
	return nil
}
