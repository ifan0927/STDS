package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/leasing/infrastructure/postgres/queries"
	"stds/backend/internal/platform/infrastructure/postgres"
)

type PartyStore struct {
	Pool *pgxpool.Pool
}

func (s PartyStore) ListParties(ctx context.Context, f application.PartyFilter) (application.PartyPage, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	rows, err := q.ListParties(ctx, queries.ListPartiesParams{
		Category: f.Category, Query: f.Query, Ordering: f.Sort,
		PageSize: int64(f.PageSize), RowOffset: int64(f.Page-1) * int64(f.PageSize),
	})
	if err != nil {
		return application.PartyPage{}, fmt.Errorf("postgres: list parties: %w", err)
	}
	total, err := q.CountParties(ctx, queries.CountPartiesParams{Category: f.Category, Query: f.Query})
	if err != nil {
		return application.PartyPage{}, fmt.Errorf("postgres: count parties: %w", err)
	}
	page := application.PartyPage{Items: make([]application.Party, len(rows)), Total: int(total)}
	for i, row := range rows {
		category := domain.PartyCategory(row.Category)
		if !category.Known() {
			return application.PartyPage{}, errors.New("postgres: unknown party category")
		}
		page.Items[i] = application.Party{ID: row.ID, Name: row.Name, Category: category, Phones: row.Phones}
	}
	return page, nil
}

func (s PartyStore) CreateParty(ctx context.Context, category domain.PartyCategory, name string, phones []string) (string, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	id, err := q.CreateParty(ctx, queries.CreatePartyParams{Category: string(category), Name: name})
	if err != nil {
		return "", fmt.Errorf("postgres: create party: %w", err)
	}
	for i, number := range phones {
		err := q.CreatePartyPhone(ctx, queries.CreatePartyPhoneParams{
			PartyID: id, Position: int16(i + 1), Number: number,
		})
		if err != nil {
			return "", fmt.Errorf("postgres: create party phone: %w", err)
		}
	}
	return id, nil
}
