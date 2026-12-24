package api_test

import (
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_012_PropertyContactContract(t *testing.T) {
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	op := spec.Paths.Value("/properties").Post
	body := op.RequestBody.Value.Content["application/json"].Schema.Value
	created := op.Responses.Status(201).Value.Content["application/json"].Schema.Value

	in := body.Properties["contactId"]
	if in == nil || slices.Contains(body.Required, "contactId") {
		t.Error("contactId must be optional in the request")
	} else if s := in.Value; !s.Type.Is("string") || s.Format != "uuid" || s.Nullable ||
		s.VisitJSON(nil) == nil || s.VisitJSON("bad-id") == nil || s.VisitJSON("00000000-0000-4000-8000-000000000001") != nil {
		t.Error("contactId must accept a UUID and reject null and malformed IDs")
	}

	out := created.Properties["contact"]
	if out == nil || slices.Contains(created.Required, "contact") {
		t.Fatal("contact must be optional in the response")
	}
	contact := out.Value
	if !contact.Type.Is("object") || contact.Nullable || contact.VisitJSON(nil) == nil {
		t.Error("contact must be an object when present, never null")
	}
	for _, field := range []string{"id", "name", "category", "phones"} {
		if contact.Properties[field] == nil || !slices.Contains(contact.Required, field) {
			t.Errorf("contact must require %s", field)
		}
	}
}
