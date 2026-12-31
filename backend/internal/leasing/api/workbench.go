package api

import (
	"context"
	"fmt"

	"github.com/oapi-codegen/runtime/types"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
)

func (h LeasingHandlers) ListWorkbenchRows(ctx context.Context, req apigen.ListWorkbenchRowsRequestObject) (apigen.ListWorkbenchRowsResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	f := application.WorkbenchFilter{
		Page: valueOr(p.Page, 1), PageSize: valueOr(p.PageSize, 20), View: string(valueOr(p.View, "all")),
	}
	f.Query = valueOr(p.Q, "")
	if p.RoomId != nil {
		f.RoomID = p.RoomId.String()
	}
	if p.PropertyId != nil {
		f.PropertyID = p.PropertyId.String()
	}
	page, err := h.App.ListWorkbenchRows.Execute(ctx, actor, f)
	if err != nil {
		return nil, err
	}
	out := apigen.ListWorkbenchRows200JSONResponse{
		Items: make([]apigen.WorkbenchRow, len(page.Items)), Page: f.Page, PageSize: f.PageSize, Total: page.Total,
	}
	for i, row := range page.Items {
		item := &out.Items[i]
		item.AllowedActions = []string{}
		if err := item.Room.Id.UnmarshalText([]byte(row.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid room ID: %w", err)
		}
		if err := item.Room.PropertyId.UnmarshalText([]byte(row.PropertyID)); err != nil {
			return nil, fmt.Errorf("api: invalid property ID: %w", err)
		}
		item.Room.PropertyDisplayName = row.PropertyDisplayName
		item.Room.Number = row.Number
		item.Room.Status = apigen.RoomStatus(row.Status)
		if d := row.Due; d != nil {
			item.Due = &apigen.WorkbenchDue{
				RentOutstanding: d.RentOutstanding, DepositOutstanding: d.DepositOutstanding,
				EarliestDueDate: types.Date{Time: d.EarliestDueDate}, OverdueDays: d.OverdueDays,
			}
		}
		if l := row.Lease; l != nil {
			item.Lease = &apigen.WorkbenchLease{
				TenantName: l.TenantName, StartDate: types.Date{Time: l.StartDate}, EndDate: types.Date{Time: l.EndDate},
				Status: apigen.WorkbenchLeaseStatus(l.Status), DaysToEnd: l.DaysToEnd, HasNext: l.HasNext,
			}
			if err := item.Lease.Id.UnmarshalText([]byte(l.ID)); err != nil {
				return nil, fmt.Errorf("api: invalid lease ID: %w", err)
			}
		}
	}
	return out, nil
}
