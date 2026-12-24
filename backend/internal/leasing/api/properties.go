package api

import (
	"context"
	"fmt"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
)

func (h LeasingHandlers) ListProperties(ctx context.Context, req apigen.ListPropertiesRequestObject) (apigen.ListPropertiesResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	f := application.PropertyFilter{
		Page: valueOr(p.Page, 1), PageSize: valueOr(p.PageSize, 20),
		Sort: string(valueOr(p.Sort, apigen.ListPropertiesParamsSortName)), Status: string(valueOr(p.Status, "")),
	}
	page, err := h.App.ListProperties.Execute(ctx, actor, f)
	if err != nil {
		return nil, err
	}
	out := apigen.ListProperties200JSONResponse{
		Items: make([]apigen.PropertyListItem, len(page.Items)), Total: page.Total, Page: f.Page, PageSize: f.PageSize,
	}
	for i, row := range page.Items {
		item := &out.Items[i]
		if err := item.Id.UnmarshalText([]byte(row.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid property ID: %w", err)
		}
		if err := item.LandlordId.UnmarshalText([]byte(row.LandlordID)); err != nil {
			return nil, fmt.Errorf("api: invalid landlord ID: %w", err)
		}
		item.DisplayName = row.DisplayName
		item.Address = row.Address
		item.LandlordName = row.LandlordName
		item.Status = apigen.PropertyStatus(row.Status)
		item.AllowedActions = row.AllowedActions
	}
	return out, nil
}
