package api_test

import (
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
)

func TestLEASE_003_PropertyFacilityContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	collection := spec.Paths.Value("/properties")
	item := spec.Paths.Value("/properties/{id}")
	for method, op := range map[string]*openapi3.Operation{"POST": collection.Post, "PUT": item.Put} {
		body := op.RequestBody.Value.Content["application/json"].Schema.Value
		ids := body.Properties["facilityIds"]
		if ids == nil || slices.Contains(body.Required, "facilityIds") {
			t.Errorf("%s must accept optional facilityIds", method)
			continue
		}
		const id = "00000000-0000-4000-8000-000000000001"
		s := ids.Value
		if !s.Type.Is("array") || s.Items == nil || s.Items.Value.Format != "uuid" ||
			s.VisitJSON([]any{}) != nil || s.VisitJSON([]any{id, id}) != nil || s.VisitJSON([]any{"bad-id"}) == nil {
			t.Errorf("%s facilityIds must allow empty arrays and repeated UUIDs and reject malformed IDs", method)
		}
	}
	response := func(op *openapi3.Operation, status int) *openapi3.Schema {
		return op.Responses.Status(status).Value.Content["application/json"].Schema.Value
	}
	for method, body := range map[string]*openapi3.Schema{
		"POST": response(collection.Post, 201), "GET": response(item.Get, 200), "PUT": response(item.Put, 200),
	} {
		out := body.Properties["facilities"]
		if out == nil || !slices.Contains(body.Required, "facilities") || !out.Value.Type.Is("array") ||
			out.Value.Items == nil || out.Value.VisitJSON([]any{}) != nil || out.Value.VisitJSON(nil) == nil {
			t.Errorf("%s must return a facilities array even when empty", method)
			continue
		}
		facility := out.Value.Items.Value
		for _, field := range []string{"id", "name", "status"} {
			if facility.Properties[field] == nil || !slices.Contains(facility.Required, field) {
				t.Errorf("%s facility must require %s", method, field)
			}
		}
	}
	listItem := response(collection.Get, 200).Properties["items"].Value.Items.Value
	if listItem.Properties["facilities"] != nil || listItem.Properties["facilityIds"] != nil {
		t.Error("property list items must omit facilities")
	}
}
