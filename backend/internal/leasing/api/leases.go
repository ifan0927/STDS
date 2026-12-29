package api

import (
	"context"
	"fmt"

	"github.com/oapi-codegen/runtime/types"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
)

func (h LeasingHandlers) CreateLease(ctx context.Context, req apigen.CreateLeaseRequestObject) (apigen.CreateLeaseResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	body := req.Body
	lease, err := h.App.CreateLease.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, application.NewLease{
		RoomID: body.RoomId.String(), TenantID: body.TenantId.String(),
		StartDate: body.StartDate.Time, EndDate: body.EndDate.Time, Cycle: string(body.Cycle),
		MonthlyRent: body.MonthlyRent, BillingHalfMonths: body.BillingHalfMonths,
		DepositAmount: body.Deposit.Amount,
	})
	if err != nil {
		return nil, err
	}
	out := apigen.CreateLease201JSONResponse{
		StartDate: types.Date{Time: lease.StartDate}, EndDate: types.Date{Time: lease.EndDate},
		Cycle: apigen.RentCycle(lease.Cycle), MonthlyRent: lease.MonthlyRent, BillingHalfMonths: lease.BillingHalfMonths,
		RentCharges:    make([]apigen.RentCharge, len(lease.RentCharges)),
		AllowedActions: []string{}, BlockedActions: []apigen.BlockedAction{},
	}
	out.Deposit.Amount = lease.DepositAmount
	out.Deposit.DueDate = types.Date{Time: lease.DepositDueDate}
	if err := out.Id.UnmarshalText([]byte(lease.ID)); err != nil {
		return nil, fmt.Errorf("api: invalid lease ID: %w", err)
	}
	if err := out.RoomId.UnmarshalText([]byte(lease.RoomID)); err != nil {
		return nil, fmt.Errorf("api: invalid room ID: %w", err)
	}
	if err := out.TenantId.UnmarshalText([]byte(lease.TenantID)); err != nil {
		return nil, fmt.Errorf("api: invalid tenant ID: %w", err)
	}
	for i, charge := range lease.RentCharges {
		out.RentCharges[i] = apigen.RentCharge{
			StartDate: types.Date{Time: charge.StartDate}, EndDate: types.Date{Time: charge.EndDate},
			DueDate: types.Date{Time: charge.DueDate}, AmountDue: charge.AmountDue,
		}
	}
	return out, nil
}
