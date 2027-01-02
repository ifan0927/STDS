package application

import (
	"context"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type AdjustRentInput struct {
	RentAdjustmentInput
	PreviewToken string
}

func (l leaseCases) adjustRent(ctx context.Context, c usecase.Call, in AdjustRentInput) (LeasePreview, error) {
	// READ COMMITTED gives the schedule a fresh snapshot after the lease lock.
	if err := l.store.LockLeaseForRentAdjustment(ctx, in.LeaseID); err != nil {
		return LeasePreview{}, err
	}
	preview, err := l.calculateRentAdjustment(ctx, in.RentAdjustmentInput)
	if err != nil {
		return LeasePreview{}, err
	}
	if preview.PreviewToken != in.PreviewToken {
		return LeasePreview{}, platform.New(domain.ErrLeaseChangeOutdated)
	}
	if err := l.store.SaveRentAdjustment(ctx, in.RentAdjustmentInput, preview, c.Actor.UserID, c.Now); err != nil {
		return LeasePreview{}, err
	}
	return preview, nil
}

func (lease *LeaseDetails) describeRentAdjustment(actor usecase.Actor) {
	if lease.Voided || !usecase.Allowed(actor, usecase.ActionLeaseAdjustRent) {
		return
	}
	action := string(usecase.ActionLeaseAdjustRent)
	available := false
	for i := range lease.Charges {
		charge := &lease.Charges[i]
		nextSupplement := i+1 < len(lease.Charges) && lease.Charges[i+1].Supplement
		if charge.Kind == "rent" && domain.CanStartRentAdjustment(charge.ReceivedAmount > 0, charge.Supplement, nextSupplement) {
			charge.AllowedActions = append(charge.AllowedActions, action)
			available = true
		}
	}
	if available {
		lease.AllowedActions = append(lease.AllowedActions, action)
	} else {
		lease.BlockedActions = append(lease.BlockedActions, BlockedAction{Action: action, Reason: "沒有未收款的期別可供調整"})
	}
}
