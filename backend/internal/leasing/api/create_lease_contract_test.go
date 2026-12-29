package api_test

import (
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
)

func TestLEASE_031_CreateLeaseContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	path := spec.Paths.Value("/leases")
	if path == nil || path.Post == nil || path.Post.RequestBody == nil || !path.Post.RequestBody.Value.Required {
		t.Fatal("POST /leases must require a body")
	}
	op := path.Post
	if key := op.Parameters.GetByInAndName("header", "Idempotency-Key"); key == nil || !key.Required {
		t.Error("Idempotency-Key must be required")
	}
	require := func(schema *openapi3.Schema, fields ...string) {
		t.Helper()
		for _, field := range fields {
			if !slices.Contains(schema.Required, field) || schema.Properties[field] == nil {
				t.Fatalf("missing required field %s", field)
			}
		}
	}
	input := op.RequestBody.Value.Content["application/json"].Schema.Value
	fields := []string{"roomId", "tenantId", "startDate", "endDate", "cycle", "monthlyRent", "billingHalfMonths"}
	require(input, "roomId", "startDate", "endDate", "cycle", "monthlyRent", "billingHalfMonths")
	if input.Properties["tenantId"] == nil || slices.Contains(input.Required, "tenantId") {
		t.Fatal("tenantId must be optional on input")
	}
	for _, field := range []string{"roomId", "tenantId"} {
		if input.Properties[field].Value.Format != "uuid" {
			t.Errorf("%s must be a UUID", field)
		}
	}
	response := op.Responses.Status(201)
	if response == nil || response.Value.Content["application/json"] == nil {
		t.Fatal("missing 201 JSON response")
	}
	lease := response.Value.Content["application/json"].Schema
	if lease.Ref != "#/components/schemas/Lease" {
		t.Fatalf("201 schema = %s, want Lease", lease.Ref)
	}
	require(lease.Value, append(fields, "id", "rentCharges", "allowedActions", "blockedActions")...)
	charges := lease.Value.Properties["rentCharges"].Value
	if !charges.Type.Is("array") || charges.Items == nil {
		t.Fatal("rentCharges must be an array")
	}
	require(charges.Items.Value, "startDate", "endDate", "dueDate", "amountDue")
}
