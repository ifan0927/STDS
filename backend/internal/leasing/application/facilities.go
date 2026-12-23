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
	ID, Name       string
	Category       domain.Category
	Status         domain.Status
	AllowedActions []string
}

type FacilityPage struct {
	Items []Facility
	Total int
}

type NewFacility struct {
	Category string
	Name     string
}

type FacilityChange struct {
	ID, Name string
}

type FacilityStore interface {
	ListFacilities(context.Context, FacilityFilter) (FacilityPage, error)
	CreateFacility(context.Context, domain.Category, string) (Facility, error)
	LockFacilityByID(context.Context, string) (Facility, error)
	UpdateFacility(context.Context, Facility) error
}

type Service struct {
	ListFacilities usecase.UseCase[FacilityFilter, FacilityPage]
	CreateFacility usecase.UseCase[NewFacility, Facility]

	RenameFacility     usecase.UseCase[FacilityChange, Facility]
	DeactivateFacility usecase.UseCase[FacilityChange, Facility]
	RestoreFacility    usecase.UseCase[FacilityChange, Facility]
}

var facilityActions = map[domain.FacilityCommand]usecase.Action{
	domain.Rename:     usecase.ActionFacilityRename,
	domain.Deactivate: usecase.ActionFacilityDeactivate,
	domain.Restore:    usecase.ActionFacilityRestore,
}

func describeFacility(actor usecase.Actor, item Facility) Facility {
	item.AllowedActions = []string{}
	for _, cmd := range []domain.FacilityCommand{domain.Rename, domain.Deactivate, domain.Restore} {
		action := facilityActions[cmd]
		if _, ok := cmd.Next(item.Status); ok && usecase.Allowed(actor, action) {
			item.AllowedActions = append(item.AllowedActions, string(action))
		}
	}
	return item
}

func NewService(deps *usecase.Deps, store FacilityStore) *Service {
	list := func(ctx context.Context, c usecase.Call, f FacilityFilter) (FacilityPage, error) {
		if platform.HasControlCharacter(f.Query) {
			return FacilityPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
		}
		page, err := store.ListFacilities(ctx, f)
		if err != nil {
			return FacilityPage{}, err
		}
		for i, item := range page.Items {
			page.Items[i] = describeFacility(c.Actor, item)
		}
		return page, nil
	}
	create := func(ctx context.Context, c usecase.Call, in NewFacility) (Facility, error) {
		category := domain.Category(in.Category)
		name, err := domain.ValidateNewFacility(category, in.Name)
		if err != nil {
			return Facility{}, err
		}
		item, err := store.CreateFacility(ctx, category, name)
		if err != nil {
			return Facility{}, err
		}
		return describeFacility(c.Actor, item), nil
	}
	change := func(cmd domain.FacilityCommand) func(context.Context, usecase.Call, FacilityChange) (Facility, error) {
		return func(ctx context.Context, c usecase.Call, in FacilityChange) (Facility, error) {
			item, err := store.LockFacilityByID(ctx, in.ID)
			if err != nil {
				return Facility{}, err
			}
			next, ok := cmd.Next(item.Status)
			if !ok {
				return Facility{}, platform.New(domain.ErrFacilityState)
			}
			if cmd == domain.Rename {
				item.Name, err = domain.ValidateNewFacility(item.Category, in.Name)
				if err != nil {
					return Facility{}, err
				}
			}
			item.Status = next
			if err := store.UpdateFacility(ctx, item); err != nil {
				return Facility{}, err
			}
			return describeFacility(c.Actor, item), nil
		}
	}
	audit := usecase.AuditTarget(func(_ NewFacility, out Facility) (string, string) {
		return "facility", out.ID
	})
	auditChange := usecase.AuditTarget(func(_ FacilityChange, out Facility) (string, string) {
		return "facility", out.ID
	})
	return &Service{
		ListFacilities: usecase.New(deps, usecase.ActionFacilityList, usecase.NoAudit[FacilityFilter, FacilityPage](), list),
		CreateFacility: usecase.New(deps, usecase.ActionFacilityCreate, audit, create),

		RenameFacility:     usecase.New(deps, facilityActions[domain.Rename], auditChange, change(domain.Rename)),
		DeactivateFacility: usecase.New(deps, facilityActions[domain.Deactivate], auditChange, change(domain.Deactivate)),
		RestoreFacility:    usecase.New(deps, facilityActions[domain.Restore], auditChange, change(domain.Restore)),
	}
}
