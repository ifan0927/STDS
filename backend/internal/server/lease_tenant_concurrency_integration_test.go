//go:build integration

package server_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"stds/backend/internal/apigen"
)

func TestLEASE_034_ConcurrentLeaseAndPartyChanges(t *testing.T) {
	unknown := apigen.FieldError{Field: "tenantId", Code: "leasing.lease_tenant_unknown", Message: "找不到此客戶，請重新選擇"}
	for _, tc := range []struct {
		name, body string
		leaseFirst bool
		refusal    apigen.FieldError
	}{
		{"LEASE-034 remove phones first", removeTenantPhones, false, leasePhoneRequired},
		{"LEASE-034 lease before removing phones", removeTenantPhones, true, tenantPhoneRequired},
		{"LEASE-034 clear identity first", clearTenantIdentity, false, leaseIdentityRequired},
		{"LEASE-034 lease before clearing identity", clearTenantIdentity, true, tenantIdentityRequired},
		{"LEASE-007 delete first", "", false, unknown},
		{"LEASE-007 lease before delete", "", true, partyHasLease},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			pool := openDB(t)
			_, in := concurrentLeaseFixture(t, pool)
			create := in.request(asStaff, "lease-"+in.RoomID)
			change := deleteParty(asAdmin, in.TenantID)
			status, refused := 204, 409
			if tc.body != "" {
				change = updateParty(asAdmin, in.TenantID, strings.Replace(tc.body, "王明", "林青", 1))
				status, refused = 200, 422
			}
			first, second := change, create
			if tc.leaseFirst {
				first, second, status = create, change, 201
			} else {
				refused = 422
			}
			before := leaseAuditStart(t, pool)
			rec := runBlockedPropertyRequest(t, ctx, pool, first, second, status, "")
			if rec.Code != refused {
				t.Errorf("second %s = %d %s, want %d %s", second.method, rec.Code, rec.Body, refused, tc.refusal.Code)
			} else {
				checkTenantProblem(tc.refusal)(t, rec.Body.Bytes())
			}

			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(t.Context()) }()
			if tc.leaseFirst {
				checkLeaseCounts(t, tx, in.RoomID, 1, 3)
				checkTenantDetails(t, tx, in.TenantID, "林青", "9", "passport", tenantPassport(in.TenantID))
				var tenant string
				if err := tx.QueryRow(ctx, "SELECT tenant_id FROM leasing_lease WHERE room_id = $1", in.RoomID).Scan(&tenant); err != nil || tenant != in.TenantID {
					t.Errorf("tenant = %q, %v, want %s", tenant, err, in.TenantID)
				}
				return
			}

			var exists, phone, identity bool
			err = tx.QueryRow(ctx, `SELECT
				EXISTS (SELECT 1 FROM leasing_party WHERE id = $1),
				EXISTS (SELECT 1 FROM leasing_party_phone WHERE party_id = $1),
				EXISTS (SELECT 1 FROM leasing_party WHERE id = $1 AND identity_type IS NOT NULL)`,
				in.TenantID).Scan(&exists, &phone, &identity)
			if err != nil || exists != (tc.body != "") || phone != (tc.body == clearTenantIdentity) || identity != (tc.body == removeTenantPhones) {
				t.Errorf("after %s: party = %t, phone = %t, identity = %t, %v", tc.name, exists, phone, identity, err)
			}
			checkLeaseRefusal(t, tx, rec, in.RoomID, create.idempotencyKey, before)
		})
	}
}
