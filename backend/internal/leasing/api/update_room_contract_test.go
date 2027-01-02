package api_test

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_016_RoomUpdateContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	path := spec.Paths.Value("/rooms/{id}")
	put := path.Put
	if put == nil || put.RequestBody == nil || !put.RequestBody.Value.Required {
		t.Fatal("PUT /rooms/{id} must require a body")
	}
	if path.Parameters.GetByInAndName("header", "Idempotency-Key") != nil ||
		put.Parameters.GetByInAndName("header", "Idempotency-Key") != nil {
		t.Error("PUT must not declare an idempotency key")
	}
	body := put.RequestBody.Value.Content["application/json"].Schema
	if body.Ref != "#/components/schemas/RoomUpdate" {
		t.Fatalf("request schema = %q, want RoomUpdate", body.Ref)
	}
	post := spec.Paths.Value("/rooms").Post
	fields := maps.Clone(post.RequestBody.Value.Content["application/json"].Schema.Value.Properties)
	delete(fields, "propertyId")
	required := slices.Clone(body.Value.Required)
	slices.Sort(required)
	if !reflect.DeepEqual(body.Value.Properties, fields) || !slices.Equal(required, []string{"hasMeter", "number", "type"}) {
		t.Error("want NewRoom fields and constraints except propertyId, with only hasMeter, number and type required")
	}
	input := map[string]any{"number": "101", "type": "suite", "hasMeter": true, "rents": []any{
		map[string]any{"cycle": "monthly", "monthlyRent": float64(8000), "billingHalfMonths": float64(2)},
	}}
	if err := body.Value.VisitJSON(input); err != nil {
		t.Fatalf("valid update: %v", err)
	}
	for key, value := range map[string]string{"propertyId": "00000000-0000-4000-8000-000000000001", "status": "inactive"} {
		input[key] = value
		if body.Value.VisitJSON(input) == nil {
			t.Errorf("PUT must reject %s", key)
		}
		delete(input, key)
	}
	ok := put.Responses.Status(200)
	if ok == nil || ok.Value.Content["application/json"].Schema.Ref != "#/components/schemas/Room" {
		t.Error("PUT must return the updated Room")
	}
}
