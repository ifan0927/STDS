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

type FacilityStore struct {
	Pool *pgxpool.Pool
}

func (s FacilityStore) ListFacilities(ctx context.Context, f application.FacilityFilter) (application.FacilityPage, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	rows, err := q.ListFacilities(ctx, queries.ListFacilitiesParams{
		Category: f.Category, Status: f.Status, Query: f.Query, Ordering: f.Sort,
		PageSize: int64(f.PageSize), RowOffset: int64(f.Page-1) * int64(f.PageSize),
	})
	if err != nil {
		return application.FacilityPage{}, fmt.Errorf("postgres: list facilities: %w", err)
	}
	total, err := q.CountFacilities(ctx, queries.CountFacilitiesParams{
		Category: f.Category, Status: f.Status, Query: f.Query,
	})
	if err != nil {
		return application.FacilityPage{}, fmt.Errorf("postgres: count facilities: %w", err)
	}
	page := application.FacilityPage{Items: make([]application.Facility, len(rows)), Total: int(total)}
	for i, r := range rows {
		category, status := domain.Category(r.Category), domain.Status(r.Status)
		if !domain.Known(category, status) {
			return application.FacilityPage{}, errors.New("postgres: unknown facility category or status")
		}
		page.Items[i] = application.Facility{ID: r.ID, Name: r.Name, Category: category, Status: status}
	}
	return page, nil
}
