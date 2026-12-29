package domain

import platform "stds/backend/internal/platform/domain"

// ValidateNewTenantContact adds the lease requirements to the party identity check.
func ValidateNewTenantContact(phones []string, identityType string, identityErr *platform.Error) platform.Errors {
	// Not implemented.
	return platform.Errors{platform.New(platform.ErrInternal)}
}
