package server_test

import (
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

const sampleReceiptID = "00000000-0000-4000-8000-000000000035"

func voidReceipt(actor, lease, receipt, reason string) contractRequest {
	body, _ := json.Marshal(map[string]string{"reason": reason})
	return contractRequest{method: "POST", path: "/leases/" + lease + "/receipts/" + receipt + "/void",
		actor: actor, idempotencyKey: "void-" + receipt, body: string(body)}
}

func TestLEASE_041_VoidReceiptPermission(t *testing.T) {
	row := usecase.Matrix()["leasing.receipt.void"]
	if row.Audit != usecase.Audited || row.AllActors || len(row.Roles) != 2 ||
		!slices.Contains(row.Roles, usecase.RoleAdmin) || !slices.Contains(row.Roles, usecase.RoleLeasingStaff) {
		t.Errorf("want audited void for admin and leasing staff only, got %+v", row)
	}
	s := newContractServer(t)
	for _, actor := range []string{activeID + ":scrivener_staff", pendingID + ":"} {
		_, rec := s.send(voidReceipt(actor, activeID, sampleReceiptID, "重複"))
		if rec.Code != 403 || decodeProblem(t, rec).Code != "platform.forbidden" {
			t.Errorf("void as %s = %d %s, want forbidden", actor, rec.Code, rec.Body)
		}
	}
}
