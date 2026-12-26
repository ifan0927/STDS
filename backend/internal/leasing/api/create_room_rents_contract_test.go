package api_test

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestLEASE_020_NewRoomRentsContract(t *testing.T) {
	rents := optionalRoomField(t, "rents")
	if !rents.Type.Is("array") || rents.Items == nil || rents.MaxItems == nil || *rents.MaxItems != 4 {
		t.Fatal("rents must be an array of at most four items")
	}
	if !strings.Contains(rents.Description, "至少") || !strings.ContainsAny(rents.Description, "一1") {
		t.Errorf("rents must document the minimum of one cycle: %q", rents.Description)
	}
	if err := rents.VisitJSON([]any{}); err != nil {
		t.Errorf("the domain must handle empty rents: %v", err)
	}
	item := rents.Items.Value
	if !item.Type.Is("object") || len(item.Properties) != 3 {
		t.Fatal("rent input must have exactly three fields")
	}
	for _, field := range []string{"cycle", "monthlyRent", "billingHalfMonths"} {
		if item.Properties[field] == nil || !slices.Contains(item.Required, field) {
			t.Fatalf("missing required rent field %s", field)
		}
	}
	cycle := item.Properties["cycle"].Value
	if !cycle.Type.Is("string") || len(cycle.Enum) != 4 {
		t.Errorf("want four rent cycles, got %v", cycle.Enum)
	}
	var all []any
	for _, name := range []string{"annual", "semiannual", "quarterly", "monthly"} {
		all = append(all, map[string]any{"cycle": name, "monthlyRent": float64(1), "billingHalfMonths": float64(2)})
	}
	if err := rents.VisitJSON(all); err != nil {
		t.Errorf("four cycles: %v", err)
	}
	if err := rents.VisitJSON([]any{all[0], all[0]}); err != nil {
		t.Errorf("the domain must handle duplicate cycles: %v", err)
	}
	withDue := map[string]any{"cycle": "monthly", "monthlyRent": float64(1), "billingHalfMonths": float64(2), "amountDue": float64(1)}
	if item.VisitJSON(withDue) == nil {
		t.Error("amountDue must not be accepted as input")
	}
	for field, max := range map[string]float64{"monthlyRent": math.MaxInt32, "billingHalfMonths": 24} {
		schema := item.Properties[field].Value
		if !schema.Type.Is("integer") || schema.Min == nil || *schema.Min != 1 || schema.Max == nil || *schema.Max != max {
			t.Errorf("%s must be an integer from 1 to %.0f", field, max)
		}
		for value, valid := range map[float64]bool{0: false, 1: true, 1.5: false, max: true, max + 1: false} {
			if err := schema.VisitJSON(value); (err == nil) != valid {
				t.Errorf("%s %v: %v, want valid = %t", field, value, err, valid)
			}
		}
	}
}
