package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/leasing/infrastructure/postgres/queries"
	platform "stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres"
)

type PropertyStore struct {
	Pool *pgxpool.Pool
}

func (s PropertyStore) ListProperties(ctx context.Context, f application.PropertyFilter) (application.PropertyPage, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	rows, err := q.ListProperties(ctx, queries.ListPropertiesParams{
		Status: f.Status, Ordering: f.Sort,
		PageSize: int64(f.PageSize), RowOffset: int64(f.Page-1) * int64(f.PageSize),
	})
	if err != nil {
		return application.PropertyPage{}, fmt.Errorf("postgres: list properties: %w", err)
	}
	total, err := q.CountProperties(ctx, f.Status)
	if err != nil {
		return application.PropertyPage{}, fmt.Errorf("postgres: count properties: %w", err)
	}
	page := application.PropertyPage{Items: make([]application.PropertyListItem, len(rows)), Total: int(total)}
	for i, row := range rows {
		status := domain.PropertyStatus(row.Status)
		if !status.Known() {
			return application.PropertyPage{}, errors.New("postgres: unknown property status")
		}
		page.Items[i] = application.PropertyListItem{
			ID: row.ID, DisplayName: row.DisplayName, Address: row.Address, Status: status,
			LandlordID: row.LandlordID, LandlordName: row.LandlordName,
		}
	}
	return page, nil
}

func (s PropertyStore) CreateProperty(ctx context.Context, name, address, landlordID string) (string, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	id, err := q.CreateProperty(ctx, queries.CreatePropertyParams{
		Name: name, Address: address, LandlordID: landlordID,
	})
	if err == nil {
		return id, nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "leasing_property_lower_name_key":
			return "", platform.AtField(domain.ErrPropertyNameTaken, "name")
		case pgErr.Code == "23503" && pgErr.ConstraintName == "leasing_property_landlord_id_fkey":
			return "", platform.AtField(domain.ErrPropertyPartyUnknown, "landlordId")
		}
	}
	return "", fmt.Errorf("postgres: create property: %w", err)
}
