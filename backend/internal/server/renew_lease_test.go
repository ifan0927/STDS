package server_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

const renewAction = "leasing.lease.renew"

func renewLease(actor, lease, end string, monthly int, token string) contractRequest {
	body, _ := json.Marshal(map[string]any{"endDate": end, "monthlyRent": monthly, "previewToken": token})
	return contractRequest{method: "POST", path: "/leases/" + lease + "/renew",
		actor: actor, idempotencyKey: "renew-" + lease, body: string(body)}
}

func sampleRenewalToken(t *testing.T) string {
	t.Helper()
	_, rec := newContractServer(t).send(renewalPreview(asStaff, activeID, "2026-12-31", 6000))
	var preview apigen.LeasePreview
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &preview) != nil || preview.PreviewToken == "" {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	return preview.PreviewToken
}

func TestLEASE_048_RenewPermission(t *testing.T) {
	s := newContractServer(t)
	token := sampleRenewalToken(t)
	for _, tc := range []struct {
		name, actor string
		status      int
		code        string
	}{
		{"LEASE-048 admin", asAdmin, 200, ""},
		{"LEASE-048 leasing staff", asStaff, 200, ""},
		{"LEASE-048 replay after role change", activeID + ":scrivener_staff", 403, "platform.forbidden"},
		{"LEASE-048 unauthenticated", asNone, 401, "platform.unauthenticated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.actor != asNone {
				_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: tc.actor})
				var me apigen.Me
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil ||
					slices.Contains(me.AllowedActions, renewAction) != (tc.status == 200) {
					t.Errorf("/me as %s = %d %s", tc.actor, rec.Code, rec.Body)
				}
			}
			_, rec := s.send(renewLease(tc.actor, activeID, "2026-12-31", 6000, token))
			if rec.Code != tc.status || tc.code != "" && decodeProblem(t, rec).Code != tc.code {
				t.Errorf("renew = %d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
		})
	}
}

func TestLEASE_048_RenewErrorDescription(t *testing.T) {
	item := loadContract(t).spec.Paths.Value("/leases/{id}/renew")
	if item == nil || item.Post == nil {
		t.Fatal("missing POST /leases/{id}/renew")
	}
	for _, code := range []string{"lease_not_found", "lease_already_voided", "renewal_property_ended",
		"renewal_end_not_later", "lease_too_long", "lease_due_not_whole", "lease_due_zero",
		"lease_period_overlap", "lease_change_outdated"} {
		if !strings.Contains(item.Post.Description, "leasing."+code) {
			t.Errorf("description omits leasing.%s", code)
		}
	}
}

func TestLEASE_048_ZeroOriginalAmount(t *testing.T) {
	schemas := loadContract(t).spec.Components.Schemas
	for _, name := range []string{"LeaseCharge", "AdjustedCharge"} {
		field := schemas[name].Value.Properties["originalAmount"]
		if field == nil || field.Value.Min == nil || *field.Value.Min != 0 {
			t.Errorf("%s.originalAmount must have minimum 0", name)
		}
	}
}
