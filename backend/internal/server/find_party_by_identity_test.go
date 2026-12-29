package server_test

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/identitynumber"
)

func (sampleParties) PartyByIdentity(context.Context, []byte) (leasing.Party, error) {
	return leasing.Party{}, platform.New(domain.ErrPartyNotFound)
}

func (p contractParties) PartyByIdentity(ctx context.Context, lookup []byte) (leasing.Party, error) {
	want, err := p.identities.Lookup(identitynumber.Passport, "TESTPASSPORT")
	if err != nil {
		return leasing.Party{}, err
	}
	if !bytes.Equal(lookup, want) {
		return p.sampleParties.PartyByIdentity(ctx, lookup)
	}
	item, err := p.PartyByID(ctx, passportPartyID)
	item.Name, item.Phones = "測試", []string{}
	return item, err
}

const findPartyPath = "/parties/find-by-identity"

func findPartyByIdentity(actor, category, kind, number string) contractRequest {
	body := fmt.Sprintf(`{"category":%q,"identityType":%q,"identityNumber":%q}`, category, kind, number)
	return contractRequest{method: "POST", path: findPartyPath, actor: actor, body: body}
}

func TestLEASE_026_FindPartyByIdentityContract(t *testing.T) {
	path := loadContract(t).spec.Paths.Value(findPartyPath)
	if path == nil || path.Post == nil || path.Post.RequestBody == nil || !path.Post.RequestBody.Value.Required {
		t.Fatal("expected POST with a required request body")
	}
	for _, ref := range slices.Concat(path.Parameters, path.Post.Parameters) {
		p := ref.Value
		if p.In == "query" || (strings.EqualFold(p.Name, "Idempotency-Key") && p.Required) {
			t.Errorf("unexpected parameter %s", p.Name)
		}
	}
	body := path.Post.RequestBody.Value.Content["application/json"]
	if body == nil || body.Schema == nil {
		t.Fatal("missing JSON body schema")
	}
	for _, field := range []string{"category", "identityType", "identityNumber"} {
		if !slices.Contains(body.Schema.Value.Required, field) || body.Schema.Value.Properties[field] == nil {
			t.Errorf("missing required %s", field)
		}
	}
	ok := path.Post.Responses.Status(200)
	if ok == nil || ok.Value.Content["application/json"] == nil || ok.Value.Content["application/json"].Schema == nil ||
		ok.Value.Content["application/json"].Schema.Ref != "#/components/schemas/Party" {
		t.Error("expected the Party schema for 200")
	}
}

func TestLEASE_026_FindPartyByIdentityRequiredFields(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, tc := range []struct{ field, body string }{
		{"category", `{"identityType":"passport","identityNumber":"TESTPASSPORT"}`},
		{"identityType", `{"category":"person","identityNumber":"TESTPASSPORT"}`},
		{"identityNumber", `{"category":"person","identityType":"passport"}`},
	} {
		req, rec := s.send(contractRequest{method: "POST", path: findPartyPath, actor: asStaff, body: tc.body})
		c.validate(t, req, rec)
		p := decodeProblem(t, rec)
		if rec.Code != 422 || p.Errors == nil || len(*p.Errors) != 1 || (*p.Errors)[0].Field != tc.field {
			t.Errorf("missing %s: want 422 on that field, got %d %s", tc.field, rec.Code, rec.Body)
		}
	}
}

func TestLEASE_026_FindPartyByIdentityAccess(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, tc := range []struct {
		actor  string
		status int
		code   string
	}{
		{asAdmin, 200, ""},
		{asStaff, 200, ""},
		{activeID + ":scrivener_staff", 403, "platform.forbidden"},
		{pendingID + ":", 403, "platform.forbidden"},
		{asNone, 401, "platform.unauthenticated"},
	} {
		req, rec := s.send(findPartyByIdentity(tc.actor, "person", "passport", "TESTPASSPORT"))
		c.validate(t, req, rec)
		if rec.Code != tc.status || (tc.code != "" && decodeProblem(t, rec).Code != tc.code) {
			t.Errorf("actor %q: got %d, want %d %s", tc.actor, rec.Code, tc.status, tc.code)
		}
	}
}
