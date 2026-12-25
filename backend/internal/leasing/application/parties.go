package application

import (
	"context"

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

type Party struct {
	ID, Name       string
	Category       domain.PartyCategory
	Phones         []string
	InUse          bool
	AllowedActions []string
	BlockedActions []BlockedAction
}

type PartyPage struct {
	Items []Party
	Total int
}

type NewParty struct {
	Category, Name string
	Phones         []string
}

type PartyUpdate struct {
	ID string
	NewParty
}

type PartyStore interface {
	PartyByID(context.Context, string) (Party, error)
	LockPartyByID(context.Context, string) (Party, error)
	LockPropertyParties(context.Context, []string) (map[string]Party, error)
	UpdateParty(context.Context, Party) error
	DeleteParty(context.Context, string) error
	CreateParty(context.Context, domain.PartyCategory, string, []string) (string, error)
	ListParties(context.Context, PartyFilter) (PartyPage, error)
}

type partyCases struct {
	store PartyStore
}

func describeParty(actor usecase.Actor, item Party) Party {
	item.AllowedActions = []string{}
	item.BlockedActions = []BlockedAction{}
	if usecase.Allowed(actor, usecase.ActionPartyUpdate) {
		item.AllowedActions = append(item.AllowedActions, string(usecase.ActionPartyUpdate))
	}
	if usecase.Allowed(actor, usecase.ActionPartyDelete) {
		action := string(usecase.ActionPartyDelete)
		if item.InUse {
			item.BlockedActions = append(item.BlockedActions, BlockedAction{Action: action, Reason: domain.ErrPartyInUse.Message()})
		} else {
			item.AllowedActions = append(item.AllowedActions, action)
		}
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
		page.Items[i] = describeParty(c.Actor, page.Items[i])
	}
	return page, nil
}

func (p partyCases) createParty(ctx context.Context, c usecase.Call, in NewParty) (Party, error) {
	category := domain.PartyCategory(in.Category)
	name, phones, err := domain.ValidateNewParty(category, in.Name, in.Phones)
	if err != nil {
		return Party{}, err
	}
	id, err := p.store.CreateParty(ctx, category, name, phones)
	if err != nil {
		return Party{}, err
	}
	return describeParty(c.Actor, Party{ID: id, Name: name, Category: category, Phones: phones}), nil
}

func (p partyCases) viewParty(ctx context.Context, c usecase.Call, id string) (Party, error) {
	item, err := p.store.PartyByID(ctx, id)
	if err != nil {
		return Party{}, err
	}
	return describeParty(c.Actor, item), nil
}

func (p partyCases) updateParty(ctx context.Context, c usecase.Call, in PartyUpdate) (Party, error) {
	item, err := p.store.LockPartyByID(ctx, in.ID)
	if err != nil {
		return Party{}, err
	}
	item.Category = domain.PartyCategory(in.Category)
	item.Name, item.Phones, err = domain.ValidateNewParty(item.Category, in.Name, in.Phones)
	if err != nil {
		return Party{}, err
	}
	if len(item.Phones) == 0 && item.InUse {
		return Party{}, platform.AtField(domain.ErrPartyPhoneRequired, "phones")
	}
	if err := p.store.UpdateParty(ctx, item); err != nil {
		return Party{}, err
	}
	return describeParty(c.Actor, item), nil
}

func (p partyCases) deleteParty(ctx context.Context, _ usecase.Call, id string) (struct{}, error) {
	item, err := p.store.LockPartyByID(ctx, id)
	if err != nil {
		return struct{}{}, err
	}
	if item.InUse {
		return struct{}{}, platform.New(domain.ErrPartyInUse)
	}
	return struct{}{}, p.store.DeleteParty(ctx, id)
}
