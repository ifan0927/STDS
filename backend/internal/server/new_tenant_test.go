package server_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func (sampleParties) CreatePartyWithDetails(context.Context, application.Party) (string, error) {
	return unreferencedPartyID, nil
}

func (p contractParties) CreatePartyWithDetails(ctx context.Context, item application.Party) (string, error) {
	existing, err := p.identities.Lookup("passport", "TESTPASSPORT")
	if err != nil {
		return "", err
	}
	if slices.Equal(item.IdentityLookup, existing) {
		return "", platform.AtField(domain.ErrPartyIdentityTaken, "identityNumber")
	}
	return p.sampleParties.CreatePartyWithDetails(ctx, item)
}

func passportTenant(number string) map[string]any {
	return map[string]any{
		"category": "person", "name": "測試", "phones": []string{"123"},
		"identityType": "passport", "identityNumber": number,
	}
}

func tenantRequest(in leaseTerms, actor, key string, tenant map[string]any) contractRequest {
	// Shadow the required tenantId of the existing lease fixture.
	body, _ := json.Marshal(struct {
		leaseTerms
		TenantID  string         `json:"tenantId,omitempty"`
		NewTenant map[string]any `json:"newTenant,omitempty"`
		Deposit   struct {
			Amount int `json:"amount"`
		} `json:"deposit"`
	}{leaseTerms: in, TenantID: in.TenantID, NewTenant: tenant})
	return contractRequest{method: "POST", path: "/leases", actor: actor, idempotencyKey: key, body: string(body)}
}

func newTenantRequest(in leaseTerms, actor, key string, tenant map[string]any) contractRequest {
	in.TenantID = ""
	return tenantRequest(in, actor, key, tenant)
}

func wantTenantFields(want ...apigen.FieldError) func(*testing.T, []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var p apigen.Problem
		if json.Unmarshal(body, &p) != nil || p.Errors == nil || len(*p.Errors) != len(want) {
			t.Fatalf("expected exactly %d field errors, got %s", len(want), body)
		}
		for _, field := range want {
			if !slices.Contains(*p.Errors, field) {
				t.Errorf("missing %+v in %s", field, body)
			}
		}
		if first := (*p.Errors)[0]; p.Code != first.Code || p.Title != first.Message {
			t.Error("problem must describe the first field error")
		}
	}
}

var newTenantTaken = apigen.FieldError{Field: "newTenant.identityNumber", Code: "leasing.party_identity_taken", Message: "此證號已有客戶"}
