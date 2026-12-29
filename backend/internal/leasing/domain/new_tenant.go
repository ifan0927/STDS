package domain

import platform "stds/backend/internal/platform/domain"

var ErrNewTenantPhoneRequired = platform.Define("leasing.new_tenant_phone_required", platform.KindInvalid, "請填寫電話")

// ValidateNewTenantContact adds the lease requirements to the party identity check.
func ValidateNewTenantContact(phones []string, identityType string, identityErr *platform.Error) platform.Errors {
	var errs platform.Errors
	if len(phones) == 0 {
		errs = append(errs, platform.AtField(ErrNewTenantPhoneRequired, "phones"))
	}
	if identityErr != nil {
		errs = append(errs, identityErr)
	} else if identityType == "" {
		errs = append(errs, platform.AtField(ErrPartyIdentityRequired, "identityNumber"))
	}
	return errs
}
