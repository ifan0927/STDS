package postgres

import (
	"context"
	"encoding/json"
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
			LandlordID: row.LandlordID, LandlordName: row.LandlordName, HasRooms: row.HasRooms,
		}
	}
	return page, nil
}

func (s PropertyStore) PropertyByID(ctx context.Context, id string) (application.Property, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	row, err := q.PropertyByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Property{}, platform.New(domain.ErrPropertyNotFound)
	}
	if err != nil {
		return application.Property{}, fmt.Errorf("postgres: read property: %w", err)
	}
	item := application.Property{
		ID: row.ID, Name: row.Name, ShortName: row.ShortName, Address: row.Address,
		FacilityNote: row.FacilityNote, Note: row.Note, Status: domain.PropertyStatus(row.Status), HasRooms: row.HasRooms,
		Landlord: application.Party{
			ID: row.LandlordID, Name: row.LandlordName,
			Category: domain.PartyCategory(row.LandlordCategory), Phones: row.LandlordPhones,
		},
	}
	if !item.Status.Known() {
		return application.Property{}, errors.New("postgres: unknown property status")
	}
	if row.ContactID != "" {
		item.Contact = &application.Party{
			ID: row.ContactID, Name: row.ContactName,
			Category: domain.PartyCategory(row.ContactCategory), Phones: row.ContactPhones,
		}
	}
	if !item.Landlord.Category.Known() || (item.Contact != nil && !item.Contact.Category.Known()) {
		return application.Property{}, errors.New("postgres: unknown party category")
	}
	if err := json.Unmarshal(row.Facilities, &item.Facilities); err != nil {
		return application.Property{}, fmt.Errorf("postgres: read property facilities: %w", err)
	}
	for _, f := range item.Facilities {
		if !domain.Known(f.Category, f.Status) {
			return application.Property{}, errors.New("postgres: unknown facility category or status")
		}
	}
	return item, nil
}

func (s PropertyStore) lockProperty(ctx context.Context, id string) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	if _, err := q.LockProperty(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.New(domain.ErrPropertyNotFound)
		}
		return fmt.Errorf("postgres: lock property: %w", err)
	}
	return nil
}

func (s PropertyStore) LockPropertyByID(ctx context.Context, id string) (application.Property, error) {
	if err := s.lockProperty(ctx, id); err != nil {
		return application.Property{}, err
	}
	// A separate statement sees rooms committed while waiting for the lock.
	return s.PropertyByID(ctx, id)
}

func (s PropertyStore) LockPropertyStatusByID(ctx context.Context, id string) (domain.PropertyStatus, error) {
	if err := s.lockProperty(ctx, id); err != nil {
		return "", err
	}
	q := queries.New(postgres.Conn(ctx, s.Pool))
	status, err := q.PropertyStatusByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("postgres: read property status: %w", err)
	}
	if !domain.PropertyStatus(status).Known() {
		return "", errors.New("postgres: unknown property status")
	}
	return domain.PropertyStatus(status), nil
}

func (s PropertyStore) LockPropertyFacilities(ctx context.Context, ids []string) ([]application.Facility, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q := queries.New(postgres.Conn(ctx, s.Pool))
	locked, err := q.LockPropertyFacilities(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("postgres: lock property facilities: %w", err)
	}
	// Read the locked set in name order with a fresh snapshot after any wait.
	rows, err := q.PropertyFacilitiesByIDs(ctx, locked)
	if err != nil {
		return nil, fmt.Errorf("postgres: read locked property facilities: %w", err)
	}
	items := make([]application.Facility, len(rows))
	for i, row := range rows {
		category, status := domain.Category(row.Category), domain.Status(row.Status)
		if !domain.Known(category, status) {
			return nil, errors.New("postgres: unknown facility category or status")
		}
		items[i] = application.Facility{ID: row.ID, Name: row.Name, Category: category, Status: status}
	}
	return items, nil
}

func (s PropertyStore) InsertProperty(ctx context.Context, in application.NewProperty) (string, error) {
	q, err := s.lockAndCheckNames(ctx, "", in.Name, in.ShortName)
	if err != nil {
		return "", err
	}
	id, err := q.CreateProperty(ctx, queries.CreatePropertyParams{
		Name: in.Name, ShortName: in.ShortName, Address: in.Address, LandlordID: in.LandlordID,
		ContactID: in.ContactID, FacilityNote: in.FacilityNote, Note: in.Note,
	})
	if err != nil {
		return "", propertyWriteError(err)
	}
	if len(in.FacilityIDs) > 0 {
		if err := replacePropertyFacilities(ctx, q, id, in.FacilityIDs); err != nil {
			return "", err
		}
	}
	return id, nil
}

func (s PropertyStore) UpdateProperty(ctx context.Context, item application.Property) error {
	q, err := s.lockAndCheckNames(ctx, item.ID, item.Name, item.ShortName)
	if err != nil {
		return err
	}
	var contactID string
	if item.Contact != nil {
		contactID = item.Contact.ID
	}
	err = q.UpdateProperty(ctx, queries.UpdatePropertyParams{
		ID: item.ID, Name: item.Name, ShortName: item.ShortName, Address: item.Address,
		LandlordID: item.Landlord.ID, ContactID: contactID, FacilityNote: item.FacilityNote, Note: item.Note,
	})
	if err != nil {
		return propertyWriteError(err)
	}
	ids := make([]string, len(item.Facilities))
	for i, f := range item.Facilities {
		ids[i] = f.ID
	}
	return replacePropertyFacilities(ctx, q, item.ID, ids)
}

func (s PropertyStore) UpdatePropertyStatus(ctx context.Context, id string, status domain.PropertyStatus) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	if err := q.UpdatePropertyStatus(ctx, queries.UpdatePropertyStatusParams{ID: id, Status: string(status)}); err != nil {
		return fmt.Errorf("postgres: update property status: %w", err)
	}
	return nil
}

func replacePropertyFacilities(ctx context.Context, q *queries.Queries, id string, ids []string) error {
	if err := q.ReplacePropertyFacilities(ctx, queries.ReplacePropertyFacilitiesParams{PropertyID: id, Ids: ids}); err != nil {
		return fmt.Errorf("postgres: replace property facilities: %w", err)
	}
	return nil
}

func (s PropertyStore) lockAndCheckNames(ctx context.Context, excludeID, name, shortName string) (*queries.Queries, error) {
	// A pool connection would release the transaction-level lock before the check.
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return nil, errors.New("postgres: property write outside a transaction")
	}
	q := queries.New(tx)
	if err := q.LockPropertyNames(ctx); err != nil {
		return nil, fmt.Errorf("postgres: lock property names: %w", err)
	}
	conflicts, err := q.PropertyNameConflicts(ctx, queries.PropertyNameConflictsParams{
		ExcludeID: excludeID, Name: name, ShortName: shortName,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: check property names: %w", err)
	}
	var errs platform.Errors
	if conflicts.NameTaken {
		errs = append(errs, platform.AtField(domain.ErrPropertyNameTaken, "name"))
	}
	if conflicts.ShortNameTaken {
		errs = append(errs, platform.AtField(domain.ErrPropertyNameTaken, "shortName"))
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return q, nil
}

func propertyWriteError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "leasing_property_lower_name_key":
			return platform.AtField(domain.ErrPropertyNameTaken, "name")
		case pgErr.Code == "23505" && pgErr.ConstraintName == "leasing_property_lower_short_name_key":
			return platform.AtField(domain.ErrPropertyNameTaken, "shortName")
		case pgErr.Code == "23503" && pgErr.ConstraintName == "leasing_property_landlord_id_fkey":
			return platform.AtField(domain.ErrPropertyPartyUnknown, "landlordId")
		case pgErr.Code == "23503" && pgErr.ConstraintName == "leasing_property_contact_id_fkey":
			return platform.AtField(domain.ErrPropertyPartyUnknown, "contactId")
		}
	}
	return fmt.Errorf("postgres: write property: %w", err)
}

func (s PropertyStore) DeleteProperty(ctx context.Context, id string) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	n, err := q.DeleteProperty(ctx, id)
	if err != nil {
		return fmt.Errorf("postgres: delete property: %w", err)
	}
	if n == 0 {
		return platform.New(domain.ErrPropertyNotFound)
	}
	return nil
}
