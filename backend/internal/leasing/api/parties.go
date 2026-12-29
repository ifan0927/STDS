package api

import (
	"context"
	"fmt"

	"github.com/oapi-codegen/runtime/types"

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
	in := partyInput(*req.Body)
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

func partyInput(body apigen.NewParty) application.NewParty {
	details := application.PartyDetails{
		RegisteredAddress: valueOr(body.RegisteredAddress, ""),
		Occupation:        valueOr(body.Occupation, ""),
		EmergencyContact:  valueOr(body.EmergencyContact, ""),
	}
	if body.BirthDate != nil {
		details.BirthDate = &body.BirthDate.Time
	}
	return application.NewParty{
		PartyDetails: details,
		Category:     string(body.Category), Name: body.Name, Phones: body.Phones,
		IdentityType: string(valueOr(body.IdentityType, "")), IdentityNumber: valueOr(body.IdentityNumber, ""),
	}
}

func (h LeasingHandlers) FindPartyByIdentity(ctx context.Context, req apigen.FindPartyByIdentityRequestObject) (apigen.FindPartyByIdentityResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	row, err := h.App.FindPartyByIdentity.Execute(ctx, actor, application.PartyIdentityQuery{
		Category: string(req.Body.Category), IdentityType: string(req.Body.IdentityType), IdentityNumber: req.Body.IdentityNumber,
	})
	if err != nil {
		return nil, err
	}
	item, err := toParty(row)
	if err != nil {
		return nil, err
	}
	return apigen.FindPartyByIdentity200JSONResponse(item), nil
}

func (h LeasingHandlers) GetParty(ctx context.Context, req apigen.GetPartyRequestObject) (apigen.GetPartyResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	row, err := h.App.ViewParty.Execute(ctx, actor, req.Id.String())
	if err != nil {
		return nil, err
	}
	item, err := toParty(row)
	if err != nil {
		return nil, err
	}
	return apigen.GetParty200JSONResponse(item), nil
}

func (h LeasingHandlers) GetPartyIdentityNumber(ctx context.Context, req apigen.GetPartyIdentityNumberRequestObject) (apigen.GetPartyIdentityNumberResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	number, err := h.App.ViewPartyIdentity.Execute(ctx, actor, req.Id.String())
	if err != nil {
		return nil, err
	}
	return apigen.GetPartyIdentityNumber200JSONResponse{
		Headers: apigen.GetPartyIdentityNumber200ResponseHeaders{CacheControl: "no-store"},
		Body:    apigen.PartyIdentityNumber{IdentityNumber: number, AllowedActions: []string{}},
	}, nil
}

func (h LeasingHandlers) UpdateParty(ctx context.Context, req apigen.UpdatePartyRequestObject) (apigen.UpdatePartyResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.PartyUpdate{ID: req.Id.String(), NewParty: partyInput(*req.Body)}
	row, err := h.App.UpdateParty.Execute(ctx, actor, in)
	if err != nil {
		return nil, err
	}
	item, err := toParty(row)
	if err != nil {
		return nil, err
	}
	return apigen.UpdateParty200JSONResponse(item), nil
}

func (h LeasingHandlers) DeleteParty(ctx context.Context, req apigen.DeletePartyRequestObject) (apigen.DeletePartyResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.App.DeleteParty.Execute(ctx, actor, req.Id.String()); err != nil {
		return nil, err
	}
	return apigen.DeleteParty204Response{}, nil
}

func toParty(row application.Party) (apigen.Party, error) {
	var item apigen.Party
	if err := item.Id.UnmarshalText([]byte(row.ID)); err != nil {
		return item, fmt.Errorf("api: invalid party ID: %w", err)
	}
	item.Name = row.Name
	item.Category = apigen.PartyCategory(row.Category)
	item.Phones = row.Phones
	if row.BirthDate != nil {
		item.BirthDate = &types.Date{Time: *row.BirthDate}
	}
	if row.RegisteredAddress != "" {
		item.RegisteredAddress = &row.RegisteredAddress
	}
	if row.Occupation != "" {
		item.Occupation = &row.Occupation
	}
	if row.EmergencyContact != "" {
		item.EmergencyContact = &row.EmergencyContact
	}
	if row.IdentityType != "" {
		kind := apigen.PartyIdentityType(row.IdentityType)
		item.IdentityType = &kind
		item.IdentityDisplay = &row.IdentityDisplay
	}
	item.AllowedActions = row.AllowedActions
	item.BlockedActions = make([]apigen.BlockedAction, len(row.BlockedActions))
	for i, blocked := range row.BlockedActions {
		item.BlockedActions[i] = apigen.BlockedAction{Action: blocked.Action, Reason: blocked.Reason}
	}
	return item, nil
}
