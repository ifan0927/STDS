package api_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
)

func TestLEASE_026_PartyIdentityContract(t *testing.T) {
	body := partyRequestSchema(t)
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	party := spec.Components.Schemas["Party"].Value
	for _, schema := range []*openapi3.Schema{body, party} {
		kind := schema.Properties["identityType"]
		if kind == nil || slices.Contains(schema.Required, "identityType") || len(kind.Value.Enum) != 4 {
			t.Fatal("want four optional identity types")
		}
		for _, value := range []string{"national_id", "resident_permit", "passport", "business_id"} {
			if err := kind.Value.VisitJSON(value); err != nil {
				t.Errorf("%s: %v", value, err)
			}
		}
	}
	if party.Properties["identityNumber"] != nil || party.Properties["identityDisplay"] == nil ||
		slices.Contains(party.Required, "identityDisplay") || body.Properties["identityDisplay"] != nil {
		t.Error("only the response may have an optional display, only the request may have a number")
	}
	number := body.Properties["identityNumber"]
	if number == nil || slices.Contains(body.Required, "identityNumber") {
		t.Fatal("want optional identityNumber")
	}
	for _, raw := range []string{"", "X-字\u200b ", strings.Repeat("Ａ", 40)} {
		if err := number.Value.VisitJSON(raw); err != nil {
			t.Errorf("format belongs to the domain: %v", err)
		}
	}
	for _, invalid := range []any{12345, strings.Repeat("1", 41)} {
		if number.Value.VisitJSON(invalid) == nil {
			t.Errorf("accepted %v", invalid)
		}
	}
}
