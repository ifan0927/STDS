package api_test

import (
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

func TestLEASE_001_CreateContractMatchesDomain(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	op := spec.Paths.Value("/facilities").Post
	if op == nil || op.RequestBody == nil || !op.RequestBody.Value.Required {
		t.Fatal("POST /facilities must require a body")
	}
	key := op.Parameters.GetByInAndName("header", "Idempotency-Key")
	if key == nil || !key.Required {
		t.Error("Idempotency-Key must be required")
	}
	body := op.RequestBody.Value.Content["application/json"].Schema.Value
	for _, field := range []string{"category", "name"} {
		if !slices.Contains(body.Required, field) || body.Properties[field] == nil {
			t.Fatalf("missing required field %s", field)
		}
	}
	if body.Properties["name"].Value.MinLength != 1 {
		t.Error("name must declare minLength 1")
	}
	// Check the effective limit on normalized names, independent of how
	// the schema allows padding around a 20-character name.
	for _, n := range []int{0, 1, 20, 21} {
		name := strings.Repeat("床", n)
		schemaErr := body.VisitJSON(map[string]any{"category": "room", "name": name})
		_, domainErr := domain.ValidateNewFacility(domain.Room, name)
		wantValid := n >= 1 && n <= 20
		if (schemaErr == nil) != wantValid || (domainErr == nil) != wantValid {
			t.Errorf("%d characters: schema = %v, domain = %v, want valid = %t", n, schemaErr, domainErr, wantValid)
		}
	}
}
