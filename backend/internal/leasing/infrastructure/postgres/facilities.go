package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/leasing/infrastructure/postgres/queries"
	platform "stds/backend/internal/platform/domain"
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

func (s FacilityStore) CreateFacility(ctx context.Context, category domain.Category, name string) (application.Facility, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	row, err := q.CreateFacility(ctx, queries.CreateFacilityParams{Category: string(category), Name: name})
	if err != nil {
		return application.Facility{}, facilityWriteError(err)
	}
	return application.Facility{
		ID: row.ID, Name: row.Name, Category: domain.Category(row.Category), Status: domain.Status(row.Status),
	}, nil
}

func facilityWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "leasing_facility_category_lower_name_key" {
		return platform.AtField(domain.ErrFacilityNameTaken, "name")
	}
	return fmt.Errorf("postgres: write facility: %w", err)
}

func (s FacilityStore) LockFacilityByID(ctx context.Context, id string) (application.Facility, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	if _, err := q.LockFacility(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return application.Facility{}, platform.New(domain.ErrFacilityNotFound)
		}
		return application.Facility{}, fmt.Errorf("postgres: lock facility: %w", err)
	}
	row, err := q.FacilityByID(ctx, id)
	if err != nil {
		return application.Facility{}, fmt.Errorf("postgres: read facility: %w", err)
	}
	category, status := domain.Category(row.Category), domain.Status(row.Status)
	if !domain.Known(category, status) {
		return application.Facility{}, errors.New("postgres: unknown facility category or status")
	}
	return application.Facility{ID: row.ID, Name: row.Name, Category: category, Status: status}, nil
}

func (s FacilityStore) UpdateFacilityName(ctx context.Context, id, name string) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	if err := q.UpdateFacilityName(ctx, queries.UpdateFacilityNameParams{ID: id, Name: name}); err != nil {
		return facilityWriteError(err)
	}
	return nil
}

func (s FacilityStore) UpdateFacilityStatus(ctx context.Context, id string, status domain.Status) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	err := q.UpdateFacilityStatus(ctx, queries.UpdateFacilityStatusParams{ID: id, Status: string(status)})
	if err != nil {
		return fmt.Errorf("postgres: update facility status: %w", err)
	}
	return nil
}
