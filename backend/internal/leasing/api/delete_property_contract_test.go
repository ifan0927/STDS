package api_test

import (
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_015_DeletePropertyConflictContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	op := spec.Paths.Value("/properties/{id}").Delete
	if op == nil || op.Responses.Value("409") == nil {
		t.Fatal("DELETE /properties/{id} must declare 409 for a property with rooms")
	}
	if op.Responses.Value("409").Value.Content["application/problem+json"] == nil {
		t.Error("409 must return a problem response")
	}
}
