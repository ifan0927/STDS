package server_test

import (
	"fmt"
	"slices"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

func adjustCharge(actor, lease, charge string, amount int) contractRequest {
	return contractRequest{method: "POST", path: "/leases/" + lease + "/charges/" + charge + "/adjust",
		actor: actor, idempotencyKey: fmt.Sprintf("adjust-%s-%d", charge, amount), body: fmt.Sprintf(`{"amount":%d}`, amount)}
}

func TestLEASE_042_AdjustChargePermission(t *testing.T) {
	row := usecase.Matrix()["leasing.charge.adjust"]
	if row.Audit != usecase.Audited || row.AllActors || len(row.Roles) != 2 ||
		!slices.Contains(row.Roles, usecase.RoleAdmin) || !slices.Contains(row.Roles, usecase.RoleLeasingStaff) {
		t.Errorf("want audited adjustment for admin and leasing staff only, got %+v", row)
	}
	s := newContractServer(t)
	for _, actor := range []string{activeID + ":scrivener_staff", pendingID + ":"} {
		_, rec := s.send(adjustCharge(actor, activeID, pendingID, 5500))
		if rec.Code != 403 || decodeProblem(t, rec).Code != "platform.forbidden" {
			t.Errorf("adjust as %s = %d %s, want forbidden", actor, rec.Code, rec.Body)
		}
	}
}
