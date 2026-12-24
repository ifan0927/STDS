package application

import (
	"cmp"
	"context"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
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
	// Preserve the idempotency hash of requests made before these fields existed.
	ShortName, FacilityNote, Note string `json:",omitempty"`
	ContactID                     string `json:",omitempty"`
}

type Property struct {
	ID, Name, DisplayName, Address string
	ShortName, FacilityNote, Note  string
	Landlord                       Party
	Contact                        *Party
	Status                         domain.PropertyStatus
	AllowedActions                 []string
}

type PropertyStore interface {
	PropertyByID(context.Context, string) (Property, error)
	InsertProperty(context.Context, NewProperty) (string, error)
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

func (p propertyCases) viewProperty(ctx context.Context, _ usecase.Call, id string) (Property, error) {
	item, err := p.store.PropertyByID(ctx, id)
	if err != nil {
		return Property{}, err
	}
	item.DisplayName = cmp.Or(item.ShortName, item.Name)
	item.AllowedActions = []string{}
	return item, nil
}

func (p propertyCases) createProperty(ctx context.Context, _ usecase.Call, in NewProperty) (Property, error) {
	var err error
	in.Name, in.Address, err = domain.ValidateNewProperty(in.Name, in.Address)
	errs := platform.AsErrors(err)
	var shortErr, facilityErr, noteErr *platform.Error
	in.ShortName, shortErr = domain.ValidatePropertyShortName(in.ShortName)
	in.FacilityNote, facilityErr = domain.ValidatePropertyNote("facilityNote", in.FacilityNote)
	in.Note, noteErr = domain.ValidatePropertyNote("note", in.Note)
	for _, fieldErr := range []*platform.Error{shortErr, facilityErr, noteErr} {
		if fieldErr != nil {
			errs = append(errs, fieldErr)
		}
	}
	if len(errs) > 0 {
		return Property{}, errs
	}
	in.ContactID = domain.SeparateContactID(in.LandlordID, in.ContactID)
	ids := []string{in.LandlordID}
	if in.ContactID != "" {
		ids = append(ids, in.ContactID)
	}
	parties, err := p.parties.LockPropertyParties(ctx, ids)
	if err != nil {
		return Property{}, err
	}
	landlord, found := parties[in.LandlordID]
	if e := domain.ValidatePropertyParty("landlordId", found, landlord.Phones); e != nil {
		errs = append(errs, e)
	}
	var contact *Party
	if in.ContactID != "" {
		party, found := parties[in.ContactID]
		if e := domain.ValidatePropertyParty("contactId", found, party.Phones); e != nil {
			errs = append(errs, e)
		}
		contact = &party
	}
	if len(errs) > 0 {
		return Property{}, errs
	}
	id, err := p.store.InsertProperty(ctx, in)
	if err != nil {
		return Property{}, err
	}
	return Property{
		ID: id, Name: in.Name, DisplayName: cmp.Or(in.ShortName, in.Name), Address: in.Address,
		ShortName: in.ShortName, FacilityNote: in.FacilityNote, Note: in.Note,
		Landlord: landlord, Contact: contact, Status: domain.Managed, AllowedActions: []string{},
	}, nil
}
