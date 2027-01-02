package api_test

import (
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

func TestLEASE_017_NewRoomContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	op := spec.Paths.Value("/rooms").Post
	if op == nil || op.RequestBody == nil || !op.RequestBody.Value.Required {
		t.Fatal("POST /rooms must require a body")
	}
	key := op.Parameters.GetByInAndName("header", "Idempotency-Key")
	if key == nil || !key.Required {
		t.Error("Idempotency-Key must be required")
	}
	schema := op.RequestBody.Value.Content["application/json"].Schema
	if schema.Ref != "#/components/schemas/NewRoom" {
		t.Errorf("request schema = %q, want NewRoom", schema.Ref)
	}
	body := schema.Value
	for _, field := range []string{"propertyId", "number", "type"} {
		if !slices.Contains(body.Required, field) || body.Properties[field] == nil {
			t.Fatalf("missing required field %s", field)
		}
	}
	const id = "00000000-0000-4000-8000-000000000001"
	if body.Properties["propertyId"].Value.Format != "uuid" ||
		body.VisitJSON(map[string]any{"propertyId": "bad-id", "number": "1", "type": "suite", "hasMeter": true}) == nil {
		t.Error("contract must reject malformed property UUIDs")
	}
	if body.Properties["number"].Value.MinLength != 1 {
		t.Error("number must declare minLength 1")
	}
	for _, n := range []int{0, 1, 20, 21} {
		number := strings.Repeat("房", n)
		if n >= 20 {
			number = " 　" + number + "　 "
		}
		schemaErr := body.VisitJSON(map[string]any{"propertyId": id, "number": number, "type": "suite", "hasMeter": true})
		_, domainErr := domain.ValidateNewRoom(number, domain.Suite)
		want := n > 0 && n <= 20
		if (schemaErr == nil) != want || (domainErr == nil) != want {
			t.Errorf("length %d: schema = %v, domain = %v, want valid = %t", n, schemaErr, domainErr, want)
		}
	}
	t.Run("LEASE-018 type matches domain", func(t *testing.T) {
		types := body.Properties["type"].Value.Enum
		if len(types) != 5 {
			t.Errorf("want exactly five room types, got %v", types)
		}
		for _, kind := range []string{"suite", "shared", "apartment", "house", "parking", "", "studio"} {
			err := body.VisitJSON(map[string]any{"propertyId": id, "number": "1", "type": kind, "hasMeter": true})
			if (err == nil) != domain.RoomType(kind).Known() {
				t.Errorf("schema disagrees with domain for type %q: %v", kind, err)
			}
		}
	})
}
