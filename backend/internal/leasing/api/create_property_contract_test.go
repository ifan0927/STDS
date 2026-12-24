package api_test

import (
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

func TestCreatePropertyContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	op := spec.Paths.Value("/properties").Post
	if op == nil || op.RequestBody == nil || !op.RequestBody.Value.Required {
		t.Fatal("POST /properties must require a body")
	}
	key := op.Parameters.GetByInAndName("header", "Idempotency-Key")
	if key == nil || !key.Required {
		t.Error("Idempotency-Key must be required")
	}
	body := op.RequestBody.Value.Content["application/json"].Schema.Value
	for _, field := range []string{"name", "address", "landlordId"} {
		if !slices.Contains(body.Required, field) || body.Properties[field] == nil {
			t.Fatalf("missing required field %s", field)
		}
	}
	if body.Properties["landlordId"].Value.Format != "uuid" ||
		body.VisitJSON(map[string]any{"name": "河岸", "address": "一號", "landlordId": "bad-id"}) == nil {
		t.Error("contract must reject malformed landlord UUIDs")
	}

	check := func(t *testing.T, field string, limit int) {
		t.Helper()
		for _, n := range []int{0, 1, limit, limit + 1} {
			raw := strings.Repeat("樓", n)
			if n >= limit {
				raw = " 　" + raw + "　 "
			}
			input := map[string]any{"name": "河岸", "address": "一號", "landlordId": "00000000-0000-4000-8000-000000000001"}
			input[field] = raw
			schemaErr := body.VisitJSON(input)
			_, _, domainErr := domain.ValidateNewProperty(input["name"].(string), input["address"].(string))
			wantValid := n > 0 && n <= limit
			if (schemaErr == nil) != wantValid || (domainErr == nil) != wantValid {
				t.Errorf("%s length %d: schema = %v, domain = %v, want valid = %t", field, n, schemaErr, domainErr, wantValid)
			}
		}
	}
	t.Run("LEASE-008 name matches domain", func(t *testing.T) { check(t, "name", 50) })
	t.Run("LEASE-010 address matches domain", func(t *testing.T) { check(t, "address", 100) })
}
