package server_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/application/usecase"
)

func (sampleLeases) LeasePeriodOverlaps(context.Context, string, time.Time, time.Time) (bool, error) {
	return false, nil
}

func (sampleLeases) InsertLease(context.Context, application.Lease) (string, error) {
	return pendingID, nil
}

type leaseTerms struct {
	RoomID            string `json:"roomId"`
	TenantID          string `json:"tenantId"`
	StartDate         string `json:"startDate"`
	EndDate           string `json:"endDate"`
	Cycle             string `json:"cycle"`
	MonthlyRent       int    `json:"monthlyRent"`
	BillingHalfMonths int    `json:"billingHalfMonths"`
}

func monthlyLease(room string) leaseTerms {
	return leaseTerms{room, inactiveID, "2026-01-01", "2026-03-11", "monthly", 5800, 2}
}

func (in leaseTerms) request(actor, key string) contractRequest {
	return in.requestWithDeposit(actor, key, map[string]any{"amount": 0})
}

func (in leaseTerms) requestWithDeposit(actor, key string, deposit map[string]any) contractRequest {
	body, _ := json.Marshal(struct {
		leaseTerms
		Deposit map[string]any `json:"deposit,omitempty"`
	}{in, deposit})
	return contractRequest{method: "POST", path: "/leases", actor: actor, idempotencyKey: key, body: string(body)}
}

func TestLEASE_031_CreateLeasePermissionAndMe(t *testing.T) {
	const action = "leasing.lease.create"
	if row, ok := usecase.Matrix()[action]; !ok || row.Audit != usecase.Audited {
		t.Errorf("%s must be registered and audited", action)
	}
	s := newContractServer(t)
	for _, tc := range []struct {
		actor   string
		allowed bool
	}{
		{asAdmin, true}, {asStaff, true}, {activeID + ":scrivener_staff", false}, {pendingID + ":", false},
	} {
		_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: tc.actor})
		var me apigen.Me
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil || slices.Contains(me.AllowedActions, action) != tc.allowed {
			t.Errorf("/me as %s = %d %s, want %s present = %t", tc.actor, rec.Code, rec.Body, action, tc.allowed)
		}
		// The scrivener reuses the staff member's key after a role change.
		_, rec = s.send(monthlyLease(activeID).request(tc.actor, "lease"))
		if tc.allowed && rec.Code != 201 || !tc.allowed && (rec.Code != 403 || decodeProblem(t, rec).Code != "platform.forbidden") {
			t.Errorf("create as %s = %d %s, allowed = %t", tc.actor, rec.Code, rec.Body, tc.allowed)
		}
	}
}
