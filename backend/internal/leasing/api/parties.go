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
		if out.Items[i], err = toParty(row); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (h LeasingHandlers) CreateParty(ctx context.Context, req apigen.CreatePartyRequestObject) (apigen.CreatePartyResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.NewParty{Category: string(req.Body.Category), Name: req.Body.Name, Phones: req.Body.Phones}
	row, err := h.App.CreateParty.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	item, err := toParty(row)
	if err != nil {
		return nil, err
	}
	return apigen.CreateParty201JSONResponse(item), nil
}

func toParty(row application.Party) (apigen.Party, error) {
	var item apigen.Party
	if err := item.Id.UnmarshalText([]byte(row.ID)); err != nil {
		return item, fmt.Errorf("api: invalid party ID: %w", err)
	}
	item.Name = row.Name
	item.Category = apigen.PartyCategory(row.Category)
	item.Phones = row.Phones
	item.AllowedActions = row.AllowedActions
	return item, nil
}
