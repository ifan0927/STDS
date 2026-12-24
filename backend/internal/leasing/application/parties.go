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

type Party struct {
	ID, Name       string
	Category       domain.PartyCategory
	Phones         []string
	AllowedActions []string
}

type PartyPage struct {
	Items []Party
	Total int
}

type NewParty struct {
	Category, Name string
	Phones         []string
}

type PartyStore interface {
	CreateParty(context.Context, domain.PartyCategory, string, []string) (string, error)
	ListParties(context.Context, PartyFilter) (PartyPage, error)
}

type partyCases struct {
	store PartyStore
}

func (p partyCases) listParties(ctx context.Context, _ usecase.Call, f PartyFilter) (PartyPage, error) {
	if platform.HasControlCharacter(f.Query) {
		return PartyPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
	}
	page, err := p.store.ListParties(ctx, f)
	if err != nil {
		return PartyPage{}, err
	}
	for i := range page.Items {
		page.Items[i].AllowedActions = []string{}
	}
	return page, nil
}

func (p partyCases) createParty(ctx context.Context, _ usecase.Call, in NewParty) (Party, error) {
	category := domain.PartyCategory(in.Category)
	name, phones, err := domain.ValidateNewParty(category, in.Name, in.Phones)
	if err != nil {
		return Party{}, err
	}
	id, err := p.store.CreateParty(ctx, category, name, phones)
	if err != nil {
		return Party{}, err
	}
	return Party{ID: id, Name: name, Category: category, Phones: phones, AllowedActions: []string{}}, nil
}
