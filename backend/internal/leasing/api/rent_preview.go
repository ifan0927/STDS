package api

import (
	"context"

	"github.com/oapi-codegen/runtime/types"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
)

func (h LeasingHandlers) PreviewRentPeriods(ctx context.Context, req apigen.PreviewRentPeriodsRequestObject) (apigen.PreviewRentPeriodsResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	preview, err := h.App.PreviewRentPeriods.Execute(ctx, actor, application.RentPreviewInput{
		RoomID: req.Id.String(), StartDate: p.StartDate.Time, EndDate: p.EndDate.Time,
		Cycle: string(p.Cycle), MonthlyRent: p.MonthlyRent,
	})
	if err != nil {
		return nil, err
	}
	out := apigen.PreviewRentPeriods200JSONResponse{
		BillingHalfMonths: preview.BillingHalfMonths, TotalAmount: preview.TotalAmount,
		Periods: make([]apigen.RentPeriod, len(preview.Periods)), AllowedActions: []string{},
	}
	for i, period := range preview.Periods {
		out.Periods[i] = apigen.RentPeriod{
			StartDate: types.Date{Time: period.StartDate}, EndDate: types.Date{Time: period.EndDate},
			DueDate: types.Date{Time: period.DueDate}, AmountDue: period.AmountDue, Partial: period.Partial,
		}
	}
	return out, nil
}
