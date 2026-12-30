package domain

import platform "stds/backend/internal/platform/domain"

// ValidateVoidReason is not implemented yet.
func ValidateVoidReason(raw string) (string, *platform.Error) {
	return "", platform.New(platform.ErrInternal)
}
