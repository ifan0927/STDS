package api

import (
	"context"
	"fmt"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application/usecase"
)

type LeasingHandlers struct {
	App *application.Service
}

func valueOr[T any](p *T, fallback T) T {
	if p != nil {
		return *p
	}
	return fallback
}

func (h LeasingHandlers) ListFacilities(ctx context.Context, req apigen.ListFacilitiesRequestObject) (apigen.ListFacilitiesResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	f := application.FacilityFilter{
		Page: valueOr(p.Page, 1), PageSize: valueOr(p.PageSize, 20),
		Sort: string(valueOr(p.Sort, apigen.Default)), Query: valueOr(p.Q, ""),
		Category: string(valueOr(p.Category, "")), Status: string(valueOr(p.Status, "")),
	}
	page, err := h.App.ListFacilities.Execute(ctx, actor, f)
	if err != nil {
		return nil, err
	}
	out := apigen.ListFacilities200JSONResponse{
		Items: make([]apigen.Facility, len(page.Items)), Total: page.Total, Page: f.Page, PageSize: f.PageSize,
	}
	for i, row := range page.Items {
		if out.Items[i], err = toFacility(row); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (h LeasingHandlers) CreateFacility(ctx context.Context, req apigen.CreateFacilityRequestObject) (apigen.CreateFacilityResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.NewFacility{Category: string(req.Body.Category), Name: req.Body.Name}
	row, err := h.App.CreateFacility.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	item, err := toFacility(row)
	if err != nil {
		return nil, err
	}
	return apigen.CreateFacility201JSONResponse(item), nil
}

func (h LeasingHandlers) RenameFacility(ctx context.Context, req apigen.RenameFacilityRequestObject) (apigen.RenameFacilityResponseObject, error) {
	in := application.FacilityChange{ID: req.Id.String(), Name: req.Body.Name}
	item, err := changeFacility(ctx, h.App.RenameFacility, in)
	return apigen.RenameFacility200JSONResponse{ChangedFacilityJSONResponse: item}, err
}

func (h LeasingHandlers) DeactivateFacility(ctx context.Context, req apigen.DeactivateFacilityRequestObject) (apigen.DeactivateFacilityResponseObject, error) {
	in := application.FacilityChange{ID: req.Id.String()}
	item, err := changeFacility(ctx, h.App.DeactivateFacility, in)
	return apigen.DeactivateFacility200JSONResponse{ChangedFacilityJSONResponse: item}, err
}

func (h LeasingHandlers) RestoreFacility(ctx context.Context, req apigen.RestoreFacilityRequestObject) (apigen.RestoreFacilityResponseObject, error) {
	in := application.FacilityChange{ID: req.Id.String()}
	item, err := changeFacility(ctx, h.App.RestoreFacility, in)
	return apigen.RestoreFacility200JSONResponse{ChangedFacilityJSONResponse: item}, err
}

func changeFacility(ctx context.Context, op usecase.UseCase[application.FacilityChange, application.Facility], in application.FacilityChange) (apigen.ChangedFacilityJSONResponse, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return apigen.ChangedFacilityJSONResponse{}, err
	}
	row, err := op.Execute(ctx, actor, in)
	if err != nil {
		return apigen.ChangedFacilityJSONResponse{}, err
	}
	item, err := toFacility(row)
	return apigen.ChangedFacilityJSONResponse(item), err
}

func toFacility(row application.Facility) (apigen.Facility, error) {
	var item apigen.Facility
	if err := item.Id.UnmarshalText([]byte(row.ID)); err != nil {
		return item, fmt.Errorf("api: invalid facility ID: %w", err)
	}
	item.Name = row.Name
	item.Category = apigen.FacilityCategory(row.Category)
	item.Status = apigen.FacilityStatus(row.Status)
	item.AllowedActions = row.AllowedActions
	return item, nil
}
