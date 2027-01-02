package server_test

import (
	"context"
	"time"

	"stds/backend/internal/leasing/application"
)

func (s sampleLeases) LockLeaseForRenewal(ctx context.Context, id string) error {
	_, err := s.LockLeaseForVoid(ctx, id)
	return err
}

func (sampleLeases) SaveRenewal(context.Context, application.RenewalInput, application.LeasePreview, string, time.Time) error {
	return nil
}
