package api_test

import (
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
)

func TestLEASE_035_DepositReceiptContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	field := func(parent *openapi3.Schema, name, kind string, required bool) *openapi3.Schema {
		t.Helper()
		ref := parent.Properties[name]
		if ref == nil || !ref.Value.Type.Is(kind) || ref.Value.Nullable || slices.Contains(parent.Required, name) != required {
			t.Fatalf("want non-null %s of type %s, required = %t", name, kind, required)
		}
		return ref.Value
	}
	checkReceipt := func(receipt *openapi3.Schema) {
		t.Helper()
		method := field(receipt, "method", "string", true)
		if len(method.Enum) != 2 || !slices.Contains(method.Enum, "cash") || !slices.Contains(method.Enum, "transfer") {
			t.Errorf("method enum = %v, want cash and transfer", method.Enum)
		}
		if field(receipt, "receivedDate", "string", true).Format != "date" {
			t.Error("receivedDate must be a calendar date")
		}
	}
	input := field(spec.Components.Schemas["NewLease"].Value, "deposit", "object", true)
	checkReceipt(field(input, "receipt", "object", false))
	output := field(spec.Components.Schemas["Lease"].Value, "deposit", "object", true)
	field(output, "receivedAmount", "integer", true)
	receipts := field(output, "receipts", "array", true)
	if receipts.Items == nil || !receipts.Items.Value.Type.Is("object") {
		t.Fatal("receipts must contain receipt objects")
	}
	item := receipts.Items.Value
	checkReceipt(item)
	if field(item, "id", "string", true).Format != "uuid" {
		t.Error("receipt id must be a UUID")
	}
	field(item, "amount", "integer", true)
	field(item, "handlerName", "string", true)
}
