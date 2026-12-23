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

type NewFacility struct {
	Category string
	Name     string
}

type FacilityStore interface {
	ListFacilities(context.Context, FacilityFilter) (FacilityPage, error)
	CreateFacility(context.Context, domain.Category, string) (Facility, error)
}

type Service struct {
	ListFacilities usecase.UseCase[FacilityFilter, FacilityPage]
	CreateFacility usecase.UseCase[NewFacility, Facility]
}

func NewService(deps *usecase.Deps, store FacilityStore) *Service {
	list := func(ctx context.Context, _ usecase.Call, f FacilityFilter) (FacilityPage, error) {
		if platform.HasControlCharacter(f.Query) {
			return FacilityPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
		}
		return store.ListFacilities(ctx, f)
	}
	create := func(ctx context.Context, _ usecase.Call, in NewFacility) (Facility, error) {
		category := domain.Category(in.Category)
		name, err := domain.ValidateNewFacility(category, in.Name)
		if err != nil {
			return Facility{}, err
		}
		return store.CreateFacility(ctx, category, name)
	}
	audit := usecase.AuditTarget(func(_ NewFacility, out Facility) (string, string) {
		return "facility", out.ID
	})
	return &Service{
		ListFacilities: usecase.New(deps, usecase.ActionFacilityList, usecase.NoAudit[FacilityFilter, FacilityPage](), list),
		CreateFacility: usecase.New(deps, usecase.ActionFacilityCreate, audit, create),
	}
}
