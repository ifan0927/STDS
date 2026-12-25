package server_test

import (
	"context"

	leasing "stds/backend/internal/leasing/application"
)

// The contract server has no public facilities.
func (sampleProperties) LockPropertyFacilities(context.Context, []string) ([]leasing.Facility, error) {
	return nil, nil
}
