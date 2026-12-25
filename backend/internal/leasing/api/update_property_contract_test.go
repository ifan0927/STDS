package api_test

import (
	"reflect"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

func TestUpdatePropertyContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	put := spec.Paths.Value("/properties/{id}").Put
	if put == nil || put.RequestBody == nil || !put.RequestBody.Value.Required {
		t.Fatal("PUT /properties/{id} must require a body")
	}
	post := spec.Paths.Value("/properties").Post
	create := post.RequestBody.Value.Content["application/json"].Schema.Value
	update := put.RequestBody.Value.Content["application/json"].Schema.Value
	if !reflect.DeepEqual(update.Properties, create.Properties) {
		t.Error("PUT must accept exactly the same fields and constraints as POST")
	}
	required := slices.Clone(update.Required)
	slices.Sort(required)
	if !slices.Equal(required, []string{"address", "landlordId", "name"}) {
		t.Errorf("required = %v, want only address, landlordId and name", required)
	}
	input := map[string]any{"name": "河岸", "address": "一號", "landlordId": "00000000-0000-4000-8000-000000000001"}
	if err := update.VisitJSON(input); err != nil {
		t.Fatalf("required fields alone must suffice: %v", err)
	}
	input["status"] = "ended"
	if update.VisitJSON(input) == nil {
		t.Error("PUT must reject status")
	}
}
