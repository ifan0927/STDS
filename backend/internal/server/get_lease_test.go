package server_test

import (
	"context"
	"testing"
	"time"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

func (s sampleLeases) LeaseByID(ctx context.Context, id string) (application.LeaseDetails, error) {
	if id != activeID {
		return application.LeaseDetails{}, platform.New(domain.ErrLeaseNotFound)
	}
	tenant, err := s.parties.LockPartyByID(ctx, unreferencedPartyID)
	if err != nil {
		return application.LeaseDetails{}, err
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	return application.LeaseDetails{
		Lease: application.Lease{
			ID: id, DepositDueDate: start,
			NewLease: application.NewLease{
				RoomID: pendingID, TenantID: tenant.ID, StartDate: start, EndDate: end,
				Cycle: "monthly", MonthlyRent: 5800, BillingHalfMonths: 2,
			},
			RentCharges: []application.RentPeriod{{StartDate: start, EndDate: end, DueDate: start, AmountDue: 5800}},
		},
		Charges: []application.LeaseCharge{{
			Cycle: "monthly", MonthlyRent: 5800,
			ID: adminID, Kind: "rent", OriginalAmount: 5800, ReceivedAmount: 5800,
			RentPeriod: application.RentPeriod{StartDate: start, EndDate: end, DueDate: start, AmountDue: 5800},
		}},
		Receipts: []application.LeaseReceipt{{
			Kind: "rent", Cycle: "monthly", StartDate: start, EndDate: end,
			VoidedReceipt: application.VoidedReceipt{Receipt: application.Receipt{
				ID: pendingID, ChargeID: adminID, Amount: 5800, Method: "cash", HandlerName: "王明", ReceivedDate: start,
			}},
			RecordedAt: start,
		}},
		OtherLeases: []application.OtherLease{{
			ID: inactiveID, TenantName: "李華",
			StartDate: start.AddDate(0, -1, 0), EndDate: start.AddDate(0, 0, -1),
		}},
		Tenant: tenant, RoomNumber: "101", PropertyID: adminID, PropertyDisplayName: "大明",
	}, nil
}

func getLease(actor, id string) contractRequest {
	return contractRequest{method: "GET", path: "/leases/" + id, actor: actor}
}

func TestLEASE_031_ViewLeasePermission(t *testing.T) {
	if row, ok := usecase.Matrix()["leasing.lease.view"]; !ok || row.Audit != usecase.NotAudited {
		t.Error("lease view must be registered without audit")
	}
	s := newContractServer(t)
	for _, actor := range []string{asAdmin, asStaff} {
		_, rec := s.send(getLease(actor, activeID))
		if rec.Code != 200 {
			t.Errorf("view as %s = %d %s", actor, rec.Code, rec.Body)
		}
	}
	for _, actor := range []string{activeID + ":scrivener_staff", pendingID + ":"} {
		_, rec := s.send(getLease(actor, activeID))
		if rec.Code != 403 || decodeProblem(t, rec).Code != "platform.forbidden" {
			t.Errorf("view as %s = %d %s, want forbidden", actor, rec.Code, rec.Body)
		}
	}
}
