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
	HasRooms                 bool
	AllowedActions           []string
	BlockedActions           []BlockedAction
}

type PropertyPage struct {
	Items []PropertyListItem
	Total int
}

type NewProperty struct {
	Name, Address, LandlordID string
	// Preserve the idempotency hash of requests made before these fields existed.
	ShortName, FacilityNote, Note string   `json:",omitempty"`
	ContactID                     string   `json:",omitempty"`
	FacilityIDs                   []string `json:",omitempty"`
}

type PropertyUpdate struct {
	ID string
	NewProperty
}

type Property struct {
	ID, Name, DisplayName, Address string
	ShortName, FacilityNote, Note  string
	Landlord                       Party
	Contact                        *Party
	Facilities                     []Facility
	Status                         domain.PropertyStatus
	HasRooms                       bool
	AllowedActions                 []string
	BlockedActions                 []BlockedAction
}

type PropertyStore interface {
	PropertyByID(context.Context, string) (Property, error)
	LockPropertyByID(context.Context, string) (Property, error)
	LockPropertyStatusByID(context.Context, string) (domain.PropertyStatus, error)
	LockPropertyFacilities(context.Context, []string) ([]Facility, error)
	UpdateProperty(context.Context, Property) error
	DeleteProperty(context.Context, string) error
	UpdatePropertyStatus(context.Context, string, domain.PropertyStatus) error
	InsertProperty(context.Context, NewProperty) (string, error)
	ListProperties(context.Context, PropertyFilter) (PropertyPage, error)
}

type propertyCases struct {
	store   PropertyStore
	parties PartyStore
}

var propertyStatusActions = map[domain.PropertyStatus]usecase.Action{
	domain.Ended:   usecase.ActionPropertyEnd,
	domain.Managed: usecase.ActionPropertyRestore,
}

func propertyActions(actor usecase.Actor, status domain.PropertyStatus, hasRooms bool) ([]string, []BlockedAction) {
	actions := []string{}
	blocked := []BlockedAction{}
	if usecase.Allowed(actor, usecase.ActionPropertyUpdate) {
		actions = append(actions, string(usecase.ActionPropertyUpdate))
	}
	for _, next := range []domain.PropertyStatus{domain.Ended, domain.Managed} {
		action := propertyStatusActions[next]
		if status.CanTransitionTo(next) && usecase.Allowed(actor, action) {
			actions = append(actions, string(action))
		}
	}
	if usecase.Allowed(actor, usecase.ActionRoomCreate) {
		action := string(usecase.ActionRoomCreate)
		if status == domain.Ended {
			blocked = append(blocked, BlockedAction{Action: action, Reason: domain.ErrRoomPropertyEnded.Message()})
		} else {
			actions = append(actions, action)
		}
	}
	if usecase.Allowed(actor, usecase.ActionPropertyDelete) {
		action := string(usecase.ActionPropertyDelete)
		if hasRooms {
			blocked = append(blocked, BlockedAction{Action: action, Reason: domain.ErrPropertyInUse.Message()})
		} else {
			actions = append(actions, action)
		}
	}
	return actions, blocked
}

func describeProperty(actor usecase.Actor, item Property) Property {
	item.DisplayName = cmp.Or(item.ShortName, item.Name)
	item.AllowedActions, item.BlockedActions = propertyActions(actor, item.Status, item.HasRooms)
	return item
}

func (p propertyCases) listProperties(ctx context.Context, c usecase.Call, f PropertyFilter) (PropertyPage, error) {
	page, err := p.store.ListProperties(ctx, f)
	if err != nil {
		return PropertyPage{}, err
	}
	for i := range page.Items {
		item := &page.Items[i]
		item.AllowedActions, item.BlockedActions = propertyActions(c.Actor, item.Status, item.HasRooms)
	}
	return page, nil
}

func (p propertyCases) viewProperty(ctx context.Context, c usecase.Call, id string) (Property, error) {
	item, err := p.store.PropertyByID(ctx, id)
	if err != nil {
		return Property{}, err
	}
	return describeProperty(c.Actor, item), nil
}

func (p propertyCases) createProperty(ctx context.Context, c usecase.Call, in NewProperty) (Property, error) {
	item, err := p.prepareProperty(ctx, &in, nil)
	if err != nil {
		return Property{}, err
	}
	item.ID, err = p.store.InsertProperty(ctx, in)
	if err != nil {
		return Property{}, err
	}
	item.Status = domain.Managed
	return describeProperty(c.Actor, item), nil
}

func (p propertyCases) updateProperty(ctx context.Context, c usecase.Call, in PropertyUpdate) (Property, error) {
	current, err := p.store.LockPropertyByID(ctx, in.ID)
	if err != nil {
		return Property{}, err
	}
	item, err := p.prepareProperty(ctx, &in.NewProperty, current.Facilities)
	if err != nil {
		return Property{}, err
	}
	item.ID, item.Status, item.HasRooms = current.ID, current.Status, current.HasRooms
	if err := p.store.UpdateProperty(ctx, item); err != nil {
		return Property{}, err
	}
	return describeProperty(c.Actor, item), nil
}

func (p propertyCases) deleteProperty(ctx context.Context, _ usecase.Call, id string) (struct{}, error) {
	item, err := p.store.LockPropertyByID(ctx, id)
	if err != nil {
		return struct{}{}, err
	}
	if item.HasRooms {
		return struct{}{}, platform.New(domain.ErrPropertyInUse)
	}
	return struct{}{}, p.store.DeleteProperty(ctx, id)
}

func (p propertyCases) endProperty(ctx context.Context, c usecase.Call, id string) (Property, error) {
	return p.changePropertyStatus(ctx, c, id, domain.Ended)
}

func (p propertyCases) restoreProperty(ctx context.Context, c usecase.Call, id string) (Property, error) {
	return p.changePropertyStatus(ctx, c, id, domain.Managed)
}

func (p propertyCases) changePropertyStatus(ctx context.Context, c usecase.Call, id string, next domain.PropertyStatus) (Property, error) {
	item, err := p.store.LockPropertyByID(ctx, id)
	if err != nil {
		return Property{}, err
	}
	if !item.Status.CanTransitionTo(next) {
		return Property{}, platform.New(domain.ErrPropertyState)
	}
	if err := p.store.UpdatePropertyStatus(ctx, item.ID, next); err != nil {
		return Property{}, err
	}
	item.Status = next
	return describeProperty(c.Actor, item), nil
}

// Normalize the input for storage and resolve parties and facilities under row locks.
func (p propertyCases) prepareProperty(ctx context.Context, in *NewProperty, current []Facility) (Property, error) {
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
	facilities, err := p.store.LockPropertyFacilities(ctx, in.FacilityIDs)
	if err != nil {
		return Property{}, err
	}
	errs = append(errs, validateFacilities(in.FacilityIDs, current, facilities, domain.ValidatePropertyFacility)...)
	if len(errs) > 0 {
		return Property{}, errs
	}
	return Property{
		Name: in.Name, Address: in.Address,
		ShortName: in.ShortName, FacilityNote: in.FacilityNote, Note: in.Note,
		Landlord: landlord, Contact: contact, Facilities: facilities,
	}, nil
}

func validateFacilities(ids []string, current, facilities []Facility,
	validate func(int, domain.Category, domain.Status, bool) *platform.Error,
) platform.Errors {
	selected := make(map[string]bool, len(current))
	for _, f := range current {
		selected[f.ID] = true
	}
	byID := make(map[string]Facility, len(facilities))
	for _, f := range facilities {
		byID[f.ID] = f
	}
	// Report each distinct selection at its first position in the request.
	seen := make(map[string]bool, len(ids))
	var errs platform.Errors
	for i, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		f := byID[id]
		if err := validate(i, f.Category, f.Status, selected[id]); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}
