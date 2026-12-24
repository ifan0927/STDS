package api_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

func partyRequestSchema(t *testing.T) *openapi3.Schema {
	t.Helper()
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	op := spec.Paths.Value("/parties").Post
	if op == nil || op.RequestBody == nil || !op.RequestBody.Value.Required {
		t.Fatal("POST /parties must require a body")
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
	return body
}

func TestLEASE_004_PartyContractMatchesDomain(t *testing.T) {
	body := partyRequestSchema(t)
	longest := strings.Repeat("名", 50)
	for _, tc := range []struct {
		category, name string
		valid          bool
	}{
		{"person", "王", true},
		{"company", " 　" + longest + "　 ", true},
		{"other", "王", false},
		{"person", "", false},
		{"company", longest + "甲", false},
	} {
		schemaErr := body.VisitJSON(map[string]any{"category": tc.category, "name": tc.name, "phones": []any{}})
		_, _, domainErr := domain.ValidateNewParty(domain.PartyCategory(tc.category), tc.name, nil)
		if (schemaErr == nil) != tc.valid || (domainErr == nil) != tc.valid {
			t.Errorf("%+v: schema = %v, domain = %v", tc, schemaErr, domainErr)
		}
	}
}

func TestLEASE_005_PhoneContractMatchesDomain(t *testing.T) {
	body := partyRequestSchema(t)
	longest := strings.Repeat("9", 20)
	for _, tc := range []struct {
		phones []string
		valid  bool
	}{
		{[]string{}, true},
		{[]string{"0"}, true},
		{[]string{longest}, true},
		{[]string{" 　" + longest + "　 ", "0", "02-123#4", "0", "-#1#-"}, true},
		{[]string{"1", "2", "3", "4", "5", "6"}, false},
		{[]string{longest + "0"}, false},
		{[]string{"1x2"}, false},
		{[]string{"１２"}, false},
		{[]string{"1 2"}, false},
		{[]string{""}, false},
		{[]string{"　 "}, false},
		{[]string{"-#"}, false},
	} {
		phones := make([]any, len(tc.phones))
		for i, number := range tc.phones {
			phones[i] = number
		}
		schemaErr := body.VisitJSON(map[string]any{"category": "person", "name": "王", "phones": phones})
		_, _, domainErr := domain.ValidateNewParty(domain.Person, "王", tc.phones)
		if (schemaErr == nil) != tc.valid || (domainErr == nil) != tc.valid {
			t.Errorf("%q: schema = %v, domain = %v, want valid = %t", tc.phones, schemaErr, domainErr, tc.valid)
		}
	}
}
