package application

import (
	"context"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type FacilityFilter struct {
	Page, PageSize   int
	Sort, Query      string
	Category, Status string
}

type Facility struct {
	ID, Name string
	Category domain.Category
	Status   domain.Status
}

type FacilityPage struct {
	Items []Facility
	Total int
}

type FacilityStore interface {
	ListFacilities(context.Context, FacilityFilter) (FacilityPage, error)
}

type Service struct {
	ListFacilities usecase.UseCase[FacilityFilter, FacilityPage]
}

func NewService(deps *usecase.Deps, store FacilityStore) *Service {
	list := func(ctx context.Context, _ usecase.Call, f FacilityFilter) (FacilityPage, error) {
		if platform.HasControlCharacter(f.Query) {
			return FacilityPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
		}
		return store.ListFacilities(ctx, f)
	}
	return &Service{
		ListFacilities: usecase.New(deps, usecase.ActionFacilityList, usecase.NoAudit[FacilityFilter, FacilityPage](), list),
	}
}
