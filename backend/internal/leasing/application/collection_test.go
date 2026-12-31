package application

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
)

func TestLEASE_043_HideCollectionActionsWithoutPermission(t *testing.T) {
	lease := LeaseDetails{
		Charges:  []LeaseCharge{{ReceivedAmount: 100}, {OutstandingAmount: 200}},
		Receipts: []LeaseReceipt{{}},
	}
	lease.describeCollections(usecase.Actor{UserID: "viewer"}, domain.Date{Year: 2026, Month: 1, Day: 1})
	for _, charge := range lease.Charges {
		if len(charge.AllowedActions) != 0 || len(charge.BlockedActions) != 0 {
			t.Errorf("exposed charge actions: %+v", charge)
		}
	}
	if len(lease.Receipts[0].AllowedActions) != 0 {
		t.Errorf("exposed receipt actions: %+v", lease.Receipts)
	}
}
