package api_test

import (
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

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

// The contract rejects empty strings before the domain sees them. Check
// both sides independently so dropping either requirement fails the test.
func TestContractUserDetailsRequiredFieldsMatchDomain(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	details := spec.Components.Schemas["UserDetails"].Value
	for name, op := range map[string]*openapi3.Operation{
		"createUser": spec.Paths.Value("/users").Post,
		"updateUser": spec.Paths.Value("/users/{id}").Put,
	} {
		if op == nil || op.RequestBody == nil || op.RequestBody.Value == nil {
			t.Errorf("%s is missing its request body", name)
			continue
		}
		body := op.RequestBody.Value.Content["application/json"]
		if body == nil || body.Schema == nil || body.Schema.Value != details {
			t.Errorf("%s JSON request body does not resolve to UserDetails", name)
		}
	}

	// A pending user with a different email exercises the update email check.
	current := domain.UserDetails{Email: "pending@estate.tw", DisplayName: "B"}
	allowedDomains := []string{"estate.tw"}
	for _, tc := range []struct {
		field string
		input domain.UserDetails
		want  domain.Code
	}{
		{"email", domain.UserDetails{DisplayName: "A"}, domain.ErrUserEmailRequired},
		{"displayName", domain.UserDetails{Email: "new@estate.tw"}, domain.ErrUserNameRequired},
	} {
		t.Run(tc.field, func(t *testing.T) {
			if !slices.Contains(details.Required, tc.field) {
				t.Errorf("UserDetails.required is missing %s", tc.field)
			}
			if min := details.Properties[tc.field].Value.MinLength; min != 1 {
				t.Errorf("UserDetails.%s minLength = %d, want 1", tc.field, min)
			}
			check := func(validator string, err error) {
				t.Helper()
				errs := domain.AsErrors(err)
				if len(errs) != 1 || errs[0].Field != tc.field || errs[0].Code != tc.want {
					t.Errorf("%s with empty %s returned %v, want %s on %s", validator, tc.field, err, tc.want.ID(), tc.field)
				}
			}
			_, err := domain.ValidateNewUser(tc.input, allowedDomains)
			check("ValidateNewUser", err)
			_, err = domain.ValidateUserUpdate(domain.UserPending, current, tc.input, allowedDomains)
			check("ValidateUserUpdate", err)
		})
	}
}
