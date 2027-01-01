package server_test

import (
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

const voidLeaseAction = "leasing.lease.void"

func voidLease(actor, lease, reason string) contractRequest {
	body, _ := json.Marshal(map[string]string{"reason": reason})
	return contractRequest{method: "POST", path: "/leases/" + lease + "/void",
		actor: actor, idempotencyKey: "void-lease-" + lease, body: string(body)}
}

func TestLEASE_049_VoidLeasePermission(t *testing.T) {
	row := usecase.Matrix()[voidLeaseAction]
	if row.Audit != usecase.Audited || row.AllActors || len(row.Roles) != 2 ||
		!slices.Contains(row.Roles, usecase.RoleAdmin) || !slices.Contains(row.Roles, usecase.RoleLeasingStaff) {
		t.Errorf("want audited lease void for admin and leasing staff only, got %+v", row)
	}
	s := newContractServer(t)
	for _, tc := range []struct {
		name, actor string
		status      int
		code        string
	}{
		{"LEASE-049 scrivener staff", activeID + ":scrivener_staff", 403, "platform.forbidden"},
		{"LEASE-049 unauthenticated", asNone, 401, "platform.unauthenticated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rec := s.send(voidLease(tc.actor, activeID, "誤建"))
			if rec.Code != tc.status || decodeProblem(t, rec).Code != tc.code {
				t.Errorf("void = %d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
		})
	}
}
