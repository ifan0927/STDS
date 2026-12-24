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

type NewProperty struct {
	Name, Address, LandlordID string
}

type Property struct {
	ID, Name, DisplayName, Address string
	Landlord                       Party
	Status                         domain.PropertyStatus
	AllowedActions                 []string
}

type PropertyStore interface {
	CreateProperty(ctx context.Context, name, address, landlordID string) (string, error)
	ListProperties(context.Context, PropertyFilter) (PropertyPage, error)
}

type propertyCases struct {
	store   PropertyStore
	parties PartyStore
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

func (p propertyCases) createProperty(ctx context.Context, _ usecase.Call, in NewProperty) (Property, error) {
	name, address, err := domain.ValidateNewProperty(in.Name, in.Address)
	if err != nil {
		return Property{}, err
	}
	id, err := p.store.CreateProperty(ctx, name, address, in.LandlordID)
	if err != nil {
		return Property{}, err
	}
	// The insert's foreign key keeps the landlord from being deleted until commit.
	landlord, err := p.parties.PartyByID(ctx, in.LandlordID)
	if err != nil {
		return Property{}, err
	}
	return Property{
		ID: id, Name: name, DisplayName: name, Address: address,
		Landlord: landlord, Status: domain.Managed, AllowedActions: []string{},
	}, nil
}
