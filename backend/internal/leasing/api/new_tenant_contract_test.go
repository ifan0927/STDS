package api_test

import (
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_036_NewTenantContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	input := spec.Components.Schemas["NewLease"].Value
	for _, field := range []string{"tenantId", "newTenant"} {
		ref := input.Properties[field]
		if ref == nil || ref.Value.Nullable || slices.Contains(input.Required, field) {
			t.Errorf("NewLease.%s must be optional and non-null", field)
		}
	}
	if ref := input.Properties["newTenant"]; ref == nil || ref.Ref != "#/components/schemas/NewParty" {
		t.Error("newTenant must use NewParty")
	}
}
