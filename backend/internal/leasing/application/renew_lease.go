package application

import (
	"context"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type RenewLeaseInput struct {
	RenewalInput
	PreviewToken string
}

func (l leaseCases) renewLease(ctx context.Context, c usecase.Call, in RenewLeaseInput) (LeasePreview, error) {
	if err := l.store.LockLeaseForRenewal(ctx, in.LeaseID); err != nil {
		return LeasePreview{}, err
	}
	preview, err := l.calculateRenewal(ctx, in.RenewalInput)
	if err != nil {
		return LeasePreview{}, err
	}
	if preview.PreviewToken != in.PreviewToken {
		return LeasePreview{}, platform.New(domain.ErrLeaseChangeOutdated)
	}
	if err := l.store.SaveRenewal(ctx, in.RenewalInput, preview, c.Actor.UserID, c.Now); err != nil {
		return LeasePreview{}, err
	}
	return preview, nil
}

func (lease *Lease) describeRenewal(actor usecase.Actor, voided, propertyEnded bool) {
	if voided || !usecase.Allowed(actor, usecase.ActionLeaseRenew) {
		return
	}
	action := string(usecase.ActionLeaseRenew)
	if propertyEnded {
		lease.BlockedActions = append(lease.BlockedActions, BlockedAction{Action: action, Reason: domain.ErrRenewalPropertyEnded.Message()})
		return
	}
	lease.AllowedActions = append(lease.AllowedActions, action)
}
