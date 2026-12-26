package api

import (
	"context"
	"fmt"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application/usecase"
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
		item.BlockedActions = toBlockedActions(row.BlockedActions)
	}
	return out, nil
}

func (h LeasingHandlers) CreateProperty(ctx context.Context, req apigen.CreatePropertyRequestObject) (apigen.CreatePropertyResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := propertyInput(*req.Body)
	row, err := h.App.CreateProperty.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	item, err := toProperty(row)
	if err != nil {
		return nil, err
	}
	return apigen.CreateProperty201JSONResponse(item), nil
}

func (h LeasingHandlers) GetProperty(ctx context.Context, req apigen.GetPropertyRequestObject) (apigen.GetPropertyResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	row, err := h.App.ViewProperty.Execute(ctx, actor, req.Id.String())
	if err != nil {
		return nil, err
	}
	item, err := toProperty(row)
	if err != nil {
		return nil, err
	}
	return apigen.GetProperty200JSONResponse(item), nil
}

func (h LeasingHandlers) UpdateProperty(ctx context.Context, req apigen.UpdatePropertyRequestObject) (apigen.UpdatePropertyResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.PropertyUpdate{ID: req.Id.String(), NewProperty: propertyInput(*req.Body)}
	row, err := h.App.UpdateProperty.Execute(ctx, actor, in)
	if err != nil {
		return nil, err
	}
	item, err := toProperty(row)
	if err != nil {
		return nil, err
	}
	return apigen.UpdateProperty200JSONResponse(item), nil
}

func (h LeasingHandlers) DeleteProperty(ctx context.Context, req apigen.DeletePropertyRequestObject) (apigen.DeletePropertyResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.App.DeleteProperty.Execute(ctx, actor, req.Id.String()); err != nil {
		return nil, err
	}
	return apigen.DeleteProperty204Response{}, nil
}

func (h LeasingHandlers) EndProperty(ctx context.Context, req apigen.EndPropertyRequestObject) (apigen.EndPropertyResponseObject, error) {
	item, err := changePropertyStatus(ctx, h.App.EndProperty, req.Id.String())
	return apigen.EndProperty200JSONResponse{ChangedPropertyJSONResponse: item}, err
}

func (h LeasingHandlers) RestoreProperty(ctx context.Context, req apigen.RestorePropertyRequestObject) (apigen.RestorePropertyResponseObject, error) {
	item, err := changePropertyStatus(ctx, h.App.RestoreProperty, req.Id.String())
	return apigen.RestoreProperty200JSONResponse{ChangedPropertyJSONResponse: item}, err
}

func changePropertyStatus(ctx context.Context, op usecase.UseCase[string, application.Property], id string) (apigen.ChangedPropertyJSONResponse, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return apigen.ChangedPropertyJSONResponse{}, err
	}
	row, err := op.Execute(ctx, actor, id)
	if err != nil {
		return apigen.ChangedPropertyJSONResponse{}, err
	}
	item, err := toProperty(row)
	return apigen.ChangedPropertyJSONResponse(item), err
}

func propertyInput(body apigen.NewProperty) application.NewProperty {
	in := application.NewProperty{
		Name: body.Name, Address: body.Address, LandlordID: body.LandlordId.String(),
		ShortName: valueOr(body.ShortName, ""), FacilityNote: valueOr(body.FacilityNote, ""), Note: valueOr(body.Note, ""),
	}
	if body.ContactId != nil {
		in.ContactID = body.ContactId.String()
	}
	if body.FacilityIds != nil {
		for _, id := range *body.FacilityIds {
			in.FacilityIDs = append(in.FacilityIDs, id.String())
		}
	}
	return in
}

func toBlockedActions(rows []application.BlockedAction) []apigen.BlockedAction {
	out := make([]apigen.BlockedAction, len(rows))
	for i, blocked := range rows {
		out[i] = apigen.BlockedAction{Action: blocked.Action, Reason: blocked.Reason}
	}
	return out
}

func toProperty(row application.Property) (apigen.Property, error) {
	out := apigen.Property{
		Name: row.Name, DisplayName: row.DisplayName, Address: row.Address,
		ShortName: row.ShortName, FacilityNote: row.FacilityNote, Note: row.Note,
		Status: apigen.PropertyStatus(row.Status), AllowedActions: row.AllowedActions,
		BlockedActions: toBlockedActions(row.BlockedActions),
	}
	if err := out.Id.UnmarshalText([]byte(row.ID)); err != nil {
		return out, fmt.Errorf("api: invalid property ID: %w", err)
	}
	landlord, err := toPropertyParty(row.Landlord)
	if err != nil {
		return out, err
	}
	out.Facilities = make([]apigen.PropertyFacility, len(row.Facilities))
	for i, f := range row.Facilities {
		item := &out.Facilities[i]
		if err := item.Id.UnmarshalText([]byte(f.ID)); err != nil {
			return out, fmt.Errorf("api: invalid property facility ID: %w", err)
		}
		item.Name, item.Status = f.Name, apigen.FacilityStatus(f.Status)
	}
	out.Landlord = landlord
	if row.Contact != nil {
		contact, err := toPropertyParty(*row.Contact)
		if err != nil {
			return out, err
		}
		out.Contact = &contact
	}
	return out, nil
}

func toPropertyParty(row application.Party) (apigen.PropertyParty, error) {
	item := apigen.PropertyParty{
		Name: row.Name, Category: apigen.PartyCategory(row.Category), Phones: row.Phones,
	}
	if err := item.Id.UnmarshalText([]byte(row.ID)); err != nil {
		return item, fmt.Errorf("api: invalid property party ID: %w", err)
	}
	return item, nil
}
