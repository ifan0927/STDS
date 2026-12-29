package application

import (
	"context"
	"errors"
	"time"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type PartyFilter struct {
	Page, PageSize int
	Sort, Query    string
	Category       string
}

type BlockedAction struct {
	Action, Reason string
}

// Omit absent details to preserve the idempotency hash of older requests.
type PartyDetails struct {
	BirthDate         *time.Time `json:",omitempty"` // calendar date at midnight UTC
	RegisteredAddress string     `json:",omitempty"`
	Occupation        string     `json:",omitempty"`
	EmergencyContact  string     `json:",omitempty"`
}

type Party struct {
	ID, Name string
	Category domain.PartyCategory
	Phones   []string
	PartyDetails
	IdentityType       string `json:",omitempty"`
	IdentityDisplay    string `json:",omitempty"`
	IdentityCiphertext []byte `json:"-"`
	IdentityLookup     []byte `json:"-"`
	InUse              bool   // Referenced by a property as landlord or contact.
	HasLeases          bool
	AllowedActions     []string
	BlockedActions     []BlockedAction
}

type PartyPage struct {
	Items []Party
	Total int
}

type NewParty struct {
	Category, Name string
	Phones         []string
	PartyDetails
	// Hash the blind index in place of the number. Invalid input must
	// remain distinct from an omitted identity without exposing the number.
	IdentityType    string `json:",omitempty"`
	IdentityNumber  string `json:"-"`
	IdentityLookup  []byte `json:"IdentityNumber,omitempty"`
	IdentityInvalid bool   `json:",omitempty"`
	identityErr     *platform.Error
}

type PartyIdentityQuery struct {
	Category, IdentityType string
	IdentityNumber         string `json:"-"`
}

type PartyUpdate struct {
	ID string
	NewParty
}

type PartyStore interface {
	PartyByID(context.Context, string) (Party, error)
	PartyByIdentity(ctx context.Context, lookup []byte) (Party, error)
	LockPartyByID(context.Context, string) (Party, error)
	LockPropertyParties(context.Context, []string) (map[string]Party, error)
	UpdateParty(context.Context, Party) error
	DeleteParty(context.Context, string) error
	CreateParty(context.Context, domain.PartyCategory, string, []string) (string, error)
	ListParties(context.Context, PartyFilter) (PartyPage, error)
}

type IdentityProtector interface {
	Lookup(kind, number string) ([]byte, error)
	Encrypt(number string) ([]byte, error)
	Decrypt(ciphertext []byte) (string, error)
}

type partyDetailsCreator interface {
	CreatePartyWithDetails(ctx context.Context, item Party) (string, error)
}

type partyCases struct {
	store      PartyStore
	identities IdentityProtector
}

// Prepare the hash even on replay. Report validation failures inside the
// use case together with the other fields so the key is refused atomically.
func (p partyCases) preparePartyIdentity(in NewParty) (NewParty, error) {
	in.IdentityLookup = nil
	in.IdentityInvalid = false
	if in.IdentityType == "" && domain.PartyIdentityBlank(in.IdentityNumber) {
		return in, nil
	}
	in.IdentityNumber, in.identityErr = domain.ValidatePartyIdentity(domain.PartyCategory(in.Category), in.IdentityType, in.IdentityNumber)
	if in.identityErr != nil {
		in.IdentityInvalid = true
		return in, nil
	}
	if p.identities == nil {
		return NewParty{}, errors.New("leasing: missing identity protector")
	}
	var err error
	in.IdentityLookup, err = p.identities.Lookup(in.IdentityType, in.IdentityNumber)
	return in, err
}

func (p partyCases) decryptPartyIdentity(item Party) (string, error) {
	if p.identities == nil {
		return "", errors.New("leasing: missing identity protector")
	}
	plain, err := p.identities.Decrypt(item.IdentityCiphertext)
	if err != nil {
		return "", err
	}
	number, invalid := domain.ValidatePartyIdentity(item.Category, item.IdentityType, plain)
	if invalid != nil {
		return "", errors.New("leasing: invalid stored identity")
	}
	return number, nil
}

func (p partyCases) describeStoredParty(actor usecase.Actor, item Party) (Party, error) {
	if item.IdentityType != "" {
		number, err := p.decryptPartyIdentity(item)
		if err != nil {
			return Party{}, err
		}
		item.IdentityDisplay = domain.PartyIdentityDisplay(item.IdentityType, number)
		item.IdentityCiphertext = nil
		item.IdentityLookup = nil
	}
	return describeParty(actor, item), nil
}

func describeParty(actor usecase.Actor, item Party) Party {
	item.AllowedActions = []string{}
	item.BlockedActions = []BlockedAction{}
	if usecase.Allowed(actor, usecase.ActionPartyUpdate) {
		item.AllowedActions = append(item.AllowedActions, string(usecase.ActionPartyUpdate))
	}
	if usecase.Allowed(actor, usecase.ActionPartyDelete) {
		action := string(usecase.ActionPartyDelete)
		if err := domain.ValidatePartyDeletion(item.InUse, item.HasLeases); err != nil {
			item.BlockedActions = append(item.BlockedActions, BlockedAction{Action: action, Reason: err.Code.Message()})
		} else {
			item.AllowedActions = append(item.AllowedActions, action)
		}
	}
	if item.IdentityType != "" && item.IdentityType != "business_id" && usecase.Allowed(actor, usecase.ActionPartyViewIdentity) {
		item.AllowedActions = append(item.AllowedActions, string(usecase.ActionPartyViewIdentity))
	}
	return item
}

func (p partyCases) listParties(ctx context.Context, c usecase.Call, f PartyFilter) (PartyPage, error) {
	if platform.HasControlCharacter(f.Query) {
		return PartyPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
	}
	page, err := p.store.ListParties(ctx, f)
	if err != nil {
		return PartyPage{}, err
	}
	for i := range page.Items {
		page.Items[i], err = p.describeStoredParty(c.Actor, page.Items[i])
		if err != nil {
			return PartyPage{}, err
		}
	}
	return page, nil
}

func (in NewParty) applyTo(item *Party, now time.Time, identityErr *platform.Error) error {
	item.Category = domain.PartyCategory(in.Category)
	var err error
	item.Name, item.Phones, err = domain.ValidateNewParty(item.Category, in.Name, in.Phones)
	errs := platform.AsErrors(err)
	if identityErr != nil {
		errs = append(errs, identityErr)
	}
	details := domain.PartyDetails{
		RegisteredAddress: in.RegisteredAddress, Occupation: in.Occupation, EmergencyContact: in.EmergencyContact,
	}
	if in.BirthDate != nil {
		y, m, d := in.BirthDate.Date()
		details.BirthDate = &domain.Date{Year: y, Month: m, Day: d}
	}
	details, err = domain.ValidatePartyDetails(item.Category, details, now)
	item.PartyDetails = PartyDetails{
		BirthDate: in.BirthDate, RegisteredAddress: details.RegisteredAddress,
		Occupation: details.Occupation, EmergencyContact: details.EmergencyContact,
	}
	return append(errs, platform.AsErrors(err)...).OrNil()
}

func (p partyCases) createParty(ctx context.Context, c usecase.Call, in NewParty) (Party, error) {
	item := Party{IdentityType: in.IdentityType}
	if err := in.applyTo(&item, c.Now, in.identityErr); err != nil {
		return Party{}, err
	}
	var err error
	if in.IdentityType == "" && item.PartyDetails == (PartyDetails{}) {
		item.ID, err = p.store.CreateParty(ctx, item.Category, item.Name, item.Phones)
	} else {
		store, ok := p.store.(partyDetailsCreator)
		if !ok {
			return Party{}, errors.New("leasing: party store does not support party details")
		}
		if in.IdentityType != "" {
			item.IdentityCiphertext, err = p.identities.Encrypt(in.IdentityNumber)
			if err != nil {
				return Party{}, err
			}
			item.IdentityLookup = in.IdentityLookup
			item.IdentityDisplay = domain.PartyIdentityDisplay(in.IdentityType, in.IdentityNumber)
		}
		item.ID, err = store.CreatePartyWithDetails(ctx, item)
		item.IdentityCiphertext, item.IdentityLookup = nil, nil
	}
	if err != nil {
		return Party{}, err
	}
	return describeParty(c.Actor, item), nil
}

func (p partyCases) findPartyByIdentity(ctx context.Context, c usecase.Call, in PartyIdentityQuery) (Party, error) {
	number, invalid := domain.ValidatePartyIdentity(domain.PartyCategory(in.Category), in.IdentityType, in.IdentityNumber)
	if invalid != nil {
		return Party{}, invalid
	}
	if p.identities == nil {
		return Party{}, errors.New("leasing: missing identity protector")
	}
	lookup, err := p.identities.Lookup(in.IdentityType, number)
	if err != nil {
		return Party{}, err
	}
	item, err := p.store.PartyByIdentity(ctx, lookup)
	if err != nil {
		return Party{}, err
	}
	return p.describeStoredParty(c.Actor, item)
}

func (p partyCases) viewParty(ctx context.Context, c usecase.Call, id string) (Party, error) {
	item, err := p.store.PartyByID(ctx, id)
	if err != nil {
		return Party{}, err
	}
	return p.describeStoredParty(c.Actor, item)
}

func (p partyCases) viewPartyIdentity(ctx context.Context, _ usecase.Call, id string) (string, error) {
	item, err := p.store.PartyByID(ctx, id)
	if err != nil {
		return "", err
	}
	if item.IdentityType == "" {
		return "", platform.New(domain.ErrPartyIdentityNotFound)
	}
	return p.decryptPartyIdentity(item)
}

func (p partyCases) updateParty(ctx context.Context, c usecase.Call, in PartyUpdate) (Party, error) {
	item, err := p.store.LockPartyByID(ctx, in.ID)
	if err != nil {
		return Party{}, err
	}
	before := domain.PartyContact{Phones: item.Phones, IdentityType: item.IdentityType}
	number, invalid := domain.ValidatePartyIdentityUpdate(domain.PartyCategory(in.Category), item.IdentityType, in.IdentityType, in.IdentityNumber)
	if err := in.applyTo(&item, c.Now, invalid); err != nil {
		return Party{}, err
	}
	after := domain.PartyContact{Phones: item.Phones, IdentityType: in.IdentityType}
	if err := domain.ValidatePartyContactUpdate(before, after, item.InUse, item.HasLeases); err != nil {
		return Party{}, err
	}
	item.IdentityType = in.IdentityType
	switch {
	case item.IdentityType == "":
		item.IdentityCiphertext, item.IdentityLookup = nil, nil
	case number != "":
		if p.identities == nil {
			return Party{}, errors.New("leasing: missing identity protector")
		}
		item.IdentityLookup, err = p.identities.Lookup(item.IdentityType, number)
		if err != nil {
			return Party{}, err
		}
		item.IdentityCiphertext, err = p.identities.Encrypt(number)
		if err != nil {
			return Party{}, err
		}
	}
	if err := p.store.UpdateParty(ctx, item); err != nil {
		return Party{}, err
	}
	return p.describeStoredParty(c.Actor, item)
}

func (p partyCases) deleteParty(ctx context.Context, _ usecase.Call, id string) (struct{}, error) {
	item, err := p.store.LockPartyByID(ctx, id)
	if err != nil {
		return struct{}{}, err
	}
	if err := domain.ValidatePartyDeletion(item.InUse, item.HasLeases); err != nil {
		return struct{}{}, err
	}
	return struct{}{}, p.store.DeleteParty(ctx, id)
}
