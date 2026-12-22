package api

import (
	"context"
	"fmt"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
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
		item := &out.Items[i]
		if err := item.Id.UnmarshalText([]byte(row.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid facility ID: %w", err)
		}
		item.Name = row.Name
		item.Category = apigen.FacilityCategory(row.Category)
		item.Status = apigen.FacilityStatus(row.Status)
		item.AllowedActions = []string{}
	}
	return out, nil
}
