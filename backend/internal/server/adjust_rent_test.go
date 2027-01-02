package server_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/application/usecase"
)

const adjustRentAction = "leasing.lease.adjust_rent"

func adjustRent(actor, lease, from string, monthly int, token string) contractRequest {
	body, _ := json.Marshal(map[string]any{"fromChargeId": from, "monthlyRent": monthly, "previewToken": token})
	return contractRequest{method: "POST", path: "/leases/" + lease + "/adjust-rent",
		actor: actor, idempotencyKey: "adjust-rent-" + lease, body: string(body)}
}

func sampleRentToken(t *testing.T) string {
	t.Helper()
	_, rec := newContractServer(t).send(adjustmentPreview(asStaff, activeID, pendingID, 6000))
	var preview apigen.LeasePreview
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &preview) != nil || preview.PreviewToken == "" {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	return preview.PreviewToken
}

func TestLEASE_047_AdjustRentPermission(t *testing.T) {
	row := usecase.Matrix()[adjustRentAction]
	if row.Audit != usecase.Audited || row.AllActors || len(row.Roles) != 2 ||
		!slices.Contains(row.Roles, usecase.RoleAdmin) || !slices.Contains(row.Roles, usecase.RoleLeasingStaff) {
		t.Errorf("want audited rent adjustment for admin and leasing staff only, got %+v", row)
	}
	s := newContractServer(t)
	token := sampleRentToken(t)
	for _, tc := range []struct {
		name, actor string
		status      int
		code        string
	}{
		{"LEASE-047 scrivener staff", activeID + ":scrivener_staff", 403, "platform.forbidden"},
		{"LEASE-047 unauthenticated", asNone, 401, "platform.unauthenticated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rec := s.send(adjustRent(tc.actor, activeID, pendingID, 6000, token))
			if rec.Code != tc.status || decodeProblem(t, rec).Code != tc.code {
				t.Errorf("adjust rent = %d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
		})
	}
}

func TestLEASE_047_AdjustRentErrorDescription(t *testing.T) {
	item := loadContract(t).spec.Paths.Value("/leases/{id}/adjust-rent")
	if item == nil || item.Post == nil {
		t.Fatal("missing POST /leases/{id}/adjust-rent")
	}
	for _, code := range []string{"lease_not_found", "lease_already_voided", "rent_period_unavailable",
		"lease_due_not_whole", "lease_due_zero", "lease_rent_unchanged", "lease_change_outdated"} {
		if !strings.Contains(item.Post.Description, "leasing."+code) {
			t.Errorf("description omits leasing.%s", code)
		}
	}
}
