package api_test

import (
	"math"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
)

func TestLEASE_035_LeaseDepositContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	required := func(parent *openapi3.Schema, name string) *openapi3.Schema {
		t.Helper()
		field := parent.Properties[name]
		if field == nil || !slices.Contains(parent.Required, name) || field.Value.Nullable {
			t.Fatalf("%s must be required and non-null", name)
		}
		return field.Value
	}
	input := required(spec.Components.Schemas["NewLease"].Value, "deposit")
	amount := required(input, "amount")
	if !input.Type.Is("object") || !amount.Type.Is("integer") || amount.Min == nil || *amount.Min != 0 ||
		amount.Max == nil || *amount.Max != math.MaxInt32 {
		t.Error("deposit.amount must be an integer from 0 to 2147483647")
	}
	output := required(spec.Components.Schemas["Lease"].Value, "deposit")
	due := required(output, "dueDate")
	if !output.Type.Is("object") || !required(output, "amount").Type.Is("integer") ||
		!due.Type.Is("string") || due.Format != "date" {
		t.Error("Lease.deposit must contain an integer amount and a calendar dueDate")
	}
}
