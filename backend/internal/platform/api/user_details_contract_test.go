package api_test

import (
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/domain"
)

// The request validator rejects a display name longer than the contract's
// maxLength before the domain checks it, so the contract and the domain
// must agree on the limit.
func TestContractDisplayNameMaxLengthIsTheDomains(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	limit := spec.Components.Schemas["UserDetails"].Value.Properties["displayName"].Value.MaxLength
	if limit == nil {
		t.Fatal("UserDetails.displayName in api/openapi.yaml has no maxLength")
	}
	if *limit != domain.DisplayNameMaxLength {
		t.Errorf("UserDetails.displayName maxLength in api/openapi.yaml = %d, domain.DisplayNameMaxLength = %d; they must be equal",
			*limit, domain.DisplayNameMaxLength)
	}
}
