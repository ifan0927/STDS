package api_test

import (
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/application/usecase"
)

// The contract's Role enum is the list of assignable roles: the request
// validator accepts exactly these, and the frontend offers exactly these.
func TestContractRolesAreTheAssignableRoles(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	var contract []string
	for _, v := range spec.Components.Schemas["Role"].Value.Enum {
		s, _ := v.(string)
		contract = append(contract, s)
	}
	var roles []string
	for _, r := range usecase.Roles() {
		roles = append(roles, string(r))
	}
	slices.Sort(contract)
	slices.Sort(roles)
	if !slices.Equal(contract, roles) {
		t.Errorf("Role enum in api/openapi.yaml = %v, usecase.Roles() = %v; they must be equal", contract, roles)
	}
}
