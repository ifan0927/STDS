package api_test

import (
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
)

func TestLEASE_003_RoomFacilityContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	for method, op := range map[string]*openapi3.Operation{
		"POST": spec.Paths.Value("/rooms").Post,
		"PUT":  spec.Paths.Value("/rooms/{id}").Put,
	} {
		body := op.RequestBody.Value.Content["application/json"].Schema.Value
		ids := body.Properties["facilityIds"]
		if ids == nil || slices.Contains(body.Required, "facilityIds") {
			t.Errorf("%s must accept optional facilityIds", method)
			continue
		}
		const id = "00000000-0000-4000-8000-000000000001"
		s := ids.Value
		if !s.Type.Is("array") || s.Items == nil || !s.Items.Value.Type.Is("string") || s.Items.Value.Format != "uuid" ||
			s.VisitJSON([]any{}) != nil || s.VisitJSON([]any{id, id}) != nil || s.VisitJSON([]any{"bad-id"}) == nil {
			t.Errorf("%s facilityIds must allow empty arrays and repeated UUIDs and reject malformed IDs", method)
		}
	}
}
