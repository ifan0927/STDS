package api_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
)

func TestPropertyDetailsContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	op := spec.Paths.Value("/properties").Post
	body := op.RequestBody.Value.Content["application/json"].Schema.Value
	created := op.Responses.Status(201).Value.Content["application/json"].Schema.Value
	for _, tc := range []struct{ test, field string }{
		{"LEASE-009 short name", "shortName"},
		{"LEASE-011 facility note", "facilityNote"},
		{"LEASE-011 note", "note"},
	} {
		t.Run(tc.test, func(t *testing.T) {
			field := tc.field
			in, out := body.Properties[field], created.Properties[field]
			if in == nil || slices.Contains(body.Required, field) {
				t.Fatalf("%s must be optional in the request", field)
			}
			if out == nil || !slices.Contains(created.Required, field) {
				t.Fatalf("%s must be required in the response", field)
			}
			for side, ref := range map[string]*openapi3.SchemaRef{"request": in, "response": out} {
				s := ref.Value
				if !s.Type.Is("string") || s.Nullable || s.VisitJSON(nil) == nil || s.VisitJSON("") != nil {
					t.Errorf("%s %s must accept empty strings and reject null", side, field)
				}
			}
			if field == "shortName" {
				longest := strings.Repeat("樓", 10)
				if in.Value.Pattern == "" || in.Value.VisitJSON(" 　"+longest+"　 ") != nil ||
					in.Value.VisitJSON(" 　"+longest+"甲　 ") == nil {
					t.Error("shortName pattern must allow padding around at most 10 characters")
				}
				return
			}
			// Leave the business limit to the domain. A single emoji may take two UTF-16 units.
			s := in.Value
			if s.MaxLength == nil || *s.MaxLength != 4000 || s.VisitJSON(strings.Repeat("🏠", 2000)) != nil ||
				s.VisitJSON(strings.Repeat("字", 4000)) != nil || s.VisitJSON(strings.Repeat("字", 4001)) == nil {
				t.Errorf("%s must allow up to 4000 units at the contract boundary", field)
			}
		})
	}
}
