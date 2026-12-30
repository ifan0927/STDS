package api_test

import (
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_041_VoidReceiptContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	path := spec.Paths.Value("/leases/{id}/receipts/{receiptId}/void")
	if path == nil || path.Post == nil || path.Post.RequestBody == nil || !path.Post.RequestBody.Value.Required {
		t.Fatal("POST to void a receipt must require a body")
	}
	op := path.Post
	input := op.RequestBody.Value.Content["application/json"].Schema.Value
	reason := input.Properties["reason"]
	if !slices.Contains(input.Required, "reason") || reason == nil || reason.Value.Nullable || !reason.Value.Type.Is("string") {
		t.Error("reason must be a required non-null string")
	}
	for _, text := range []string{
		"leasing.receipt_not_found", "找不到此收款紀錄",
		"leasing.receipt_already_voided", "此筆收款已作廢",
		"leasing.void_reason_required", "請填寫作廢原因",
		"leasing.void_reason_too_long", "作廢原因最多 200 個字",
	} {
		if !strings.Contains(op.Description, text) {
			t.Errorf("missing %q in operation description", text)
		}
	}
	response := op.Responses.Status(200)
	if response == nil || response.Value.Content["application/json"] == nil {
		t.Fatal("missing 200 JSON response")
	}
	output := response.Value.Content["application/json"].Schema.Value
	for _, name := range []string{"id", "chargeId", "amount", "method", "receivedDate", "handlerName",
		"voidedByName", "voidedAt", "reason", "allowedActions"} {
		if !slices.Contains(output.Required, name) || output.Properties[name] == nil || output.Properties[name].Value.Nullable {
			t.Errorf("missing required non-null %s", name)
		}
	}
}
