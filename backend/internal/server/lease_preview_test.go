package server_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

func adjustmentPreview(actor, lease, charge string, monthly int) contractRequest {
	path := fmt.Sprintf("/leases/%s/rent-adjustment-preview?fromChargeId=%s&monthlyRent=%d", lease, charge, monthly)
	return contractRequest{method: "GET", path: path, actor: actor}
}

func renewalPreview(actor, lease, end string, monthly int) contractRequest {
	path := fmt.Sprintf("/leases/%s/renewal-preview?endDate=%s&monthlyRent=%d", lease, end, monthly)
	return contractRequest{method: "GET", path: path, actor: actor}
}

func TestLEASE_047_PreviewPermissionsAndMe(t *testing.T) {
	s := newContractServer(t)
	for _, tc := range []struct {
		actor  string
		status int
		code   string
	}{
		{asStaff, 200, ""}, {asAdmin, 200, ""},
		{activeID + ":scrivener_staff", 403, "platform.forbidden"},
		{asNone, 401, "platform.unauthenticated"},
	} {
		var me apigen.Me
		if tc.actor != asNone {
			_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: tc.actor})
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil {
				t.Fatalf("/me as %s = %d %s", tc.actor, rec.Code, rec.Body)
			}
		}
		check := func(t *testing.T, action string, request contractRequest) {
			t.Helper()
			if slices.Contains(me.AllowedActions, action) != (tc.status == 200) {
				t.Errorf("/me as %s: unexpected permissions for %s: %v", tc.actor, action, me.AllowedActions)
			}
			_, rec := s.send(request)
			if rec.Code != tc.status || tc.code != "" && decodeProblem(t, rec).Code != tc.code {
				t.Errorf("%s as %s = %d %s, want %d %s", request.path, tc.actor, rec.Code, rec.Body, tc.status, tc.code)
			}
		}
		t.Run(fmt.Sprintf("LEASE-047 adjustment %d %s", tc.status, tc.actor), func(t *testing.T) {
			check(t, "leasing.lease.preview_rent_adjustment", adjustmentPreview(tc.actor, activeID, pendingID, 6000))
		})
		t.Run(fmt.Sprintf("LEASE-048 renewal %d %s", tc.status, tc.actor), func(t *testing.T) {
			check(t, "leasing.lease.preview_renewal", renewalPreview(tc.actor, activeID, "2026-12-31", 6000))
		})
	}
}

func TestLEASE_047_PreviewErrorDescriptions(t *testing.T) {
	spec := loadContract(t).spec
	check := func(t *testing.T, path string, codes ...string) {
		t.Helper()
		item := spec.Paths.Value("/leases/{id}/" + path)
		if item == nil || item.Get == nil {
			t.Fatalf("missing GET %s", path)
		}
		for _, code := range append(codes, "lease_not_found", "lease_already_voided", "lease_due_not_whole", "lease_due_zero") {
			if !strings.Contains(item.Get.Description, "leasing."+code) {
				t.Errorf("%s description omits leasing.%s", path, code)
			}
		}
	}
	t.Run("LEASE-047 adjustment errors", func(t *testing.T) {
		check(t, "rent-adjustment-preview", "rent_period_unavailable", "lease_rent_unchanged")
	})
	t.Run("LEASE-048 renewal errors", func(t *testing.T) {
		check(t, "renewal-preview", "renewal_property_ended", "renewal_end_not_later", "lease_too_long", "lease_period_overlap")
	})
}
