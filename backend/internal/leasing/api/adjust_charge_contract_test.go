package api_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_042_AdjustChargeContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	path := spec.Paths.Value("/leases/{id}/charges/{chargeId}/adjust")
	if path == nil || path.Post == nil || path.Post.RequestBody == nil || !path.Post.RequestBody.Value.Required {
		t.Fatal("POST to adjust a charge must require a body")
	}
	op := path.Post
	input := op.RequestBody.Value.Content["application/json"].Schema.Value
	amount := input.Properties["amount"]
	if !slices.Contains(input.Required, "amount") || amount == nil || amount.Value.Nullable || !amount.Value.Type.Is("integer") {
		t.Fatal("amount must be a required non-null integer")
	}
	for value, valid := range map[float64]bool{-1: false, 0: true, 1.5: false, math.MaxInt32: true, math.MaxInt32 + 1: false} {
		if err := input.VisitJSON(map[string]any{"amount": value}); (err == nil) != valid {
			t.Errorf("amount %v: %v, want valid = %t", value, err, valid)
		}
	}
	for _, text := range []string{
		"leasing.charge_not_found", "找不到此收款項目",
		"leasing.charge_has_receipts", "此款項已有收款，請先作廢收款紀錄",
		"leasing.charge_amount_unchanged", "應繳金額沒有變更",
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
	for _, name := range []string{"chargeId", "originalAmount", "amountDue", "adjustedByName", "adjustedAt", "allowedActions"} {
		if !slices.Contains(output.Required, name) || output.Properties[name] == nil || output.Properties[name].Value.Nullable {
			t.Fatalf("missing required non-null %s", name)
		}
	}
	actions := output.Properties["allowedActions"].Value
	if !actions.Type.Is("array") || actions.MaxItems == nil || *actions.MaxItems != 0 {
		t.Error("allowedActions must be an empty array")
	}
}

func TestLEASE_042_LeaseAmountMinimums(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	created := spec.Paths.Value("/leases").Post.Responses.Status(201).Value.Content["application/json"].Schema.Value
	details := spec.Paths.Value("/leases/{id}").Get.Responses.Status(200).Value.Content["application/json"].Schema.Value
	for name, field := range map[string]struct {
		min  *float64
		want float64
	}{
		"created period":   {created.Properties["rentCharges"].Value.Items.Value.Properties["amountDue"].Value.Min, 1},
		"current period":   {details.Properties["rentCharges"].Value.Items.Value.Properties["amountDue"].Value.Min, 0},
		"total":            {details.Properties["rentTotalAmount"].Value.Min, 0},
		"deposit":          {details.Properties["deposit"].Value.Properties["amount"].Value.Min, 0},
		"full installment": {details.Properties["amountDue"].Value.Min, 1},
	} {
		if field.min == nil || *field.min != field.want {
			t.Errorf("%s must have minimum %v", name, field.want)
		}
	}
}
