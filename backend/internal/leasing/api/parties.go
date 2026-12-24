package api

import (
	"context"
	"fmt"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
)

func (h LeasingHandlers) ListParties(ctx context.Context, req apigen.ListPartiesRequestObject) (apigen.ListPartiesResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	f := application.PartyFilter{
		Page: valueOr(p.Page, 1), PageSize: valueOr(p.PageSize, 20),
		Sort:  string(valueOr(p.Sort, apigen.ListPartiesParamsSortName)),
		Query: valueOr(p.Q, ""), Category: string(valueOr(p.Category, "")),
	}
	page, err := h.App.ListParties.Execute(ctx, actor, f)
	if err != nil {
		return nil, err
	}
	out := apigen.ListParties200JSONResponse{
		Items: make([]apigen.Party, len(page.Items)), Total: page.Total, Page: f.Page, PageSize: f.PageSize,
	}
	for i, row := range page.Items {
		item := &out.Items[i]
		if err := item.Id.UnmarshalText([]byte(row.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid party ID: %w", err)
		}
		item.Name = row.Name
		item.Category = apigen.PartyCategory(row.Category)
		item.Phones = row.Phones
		item.AllowedActions = row.AllowedActions
	}
	return out, nil
}
