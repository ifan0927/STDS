package application

import (
	"context"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
)

type PropertyFilter struct {
	Page, PageSize int
	Sort, Status   string
}

type PropertyListItem struct {
	ID, DisplayName, Address string
	LandlordID, LandlordName string
	Status                   domain.PropertyStatus
	AllowedActions           []string
}

type PropertyPage struct {
	Items []PropertyListItem
	Total int
}

type PropertyStore interface {
	ListProperties(context.Context, PropertyFilter) (PropertyPage, error)
}

type propertyCases struct {
	store PropertyStore
}

func (p propertyCases) listProperties(ctx context.Context, _ usecase.Call, f PropertyFilter) (PropertyPage, error) {
	page, err := p.store.ListProperties(ctx, f)
	if err != nil {
		return PropertyPage{}, err
	}
	for i := range page.Items {
		page.Items[i].AllowedActions = []string{}
	}
	return page, nil
}
