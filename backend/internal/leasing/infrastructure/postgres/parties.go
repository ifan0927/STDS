package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/leasing/infrastructure/postgres/queries"
	platform "stds/backend/internal/platform/domain"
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
		page.Items[i] = application.Party{
			ID: row.ID, Name: row.Name, Category: category, Phones: row.Phones, InUse: row.InUse, HasLeases: row.HasLeases,
			PartyDetails: partyDetails(row.BirthDate, row.RegisteredAddress, row.Occupation, row.EmergencyContact),
			IdentityType: row.IdentityType.String, IdentityCiphertext: row.IdentityCiphertext,
		}
	}
	return page, nil
}

func partyDetails(birth pgtype.Date, address, occupation, contact pgtype.Text) application.PartyDetails {
	details := application.PartyDetails{
		RegisteredAddress: address.String, Occupation: occupation.String, EmergencyContact: contact.String,
	}
	if birth.Valid {
		details.BirthDate = &birth.Time
	}
	return details
}

func partyBirthDate(d *time.Time) pgtype.Date {
	if d == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *d, Valid: true}
}

func optionalText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func (s PartyStore) CreateParty(ctx context.Context, category domain.PartyCategory, name string, phones []string) (string, error) {
	return s.CreatePartyWithDetails(ctx, application.Party{Category: category, Name: name, Phones: phones})
}

func (s PartyStore) CreatePartyWithDetails(ctx context.Context, item application.Party) (string, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	id, err := q.CreateParty(ctx, queries.CreatePartyParams{
		Category: string(item.Category), Name: item.Name,
		BirthDate: partyBirthDate(item.BirthDate), RegisteredAddress: optionalText(item.RegisteredAddress),
		Occupation: optionalText(item.Occupation), EmergencyContact: optionalText(item.EmergencyContact),
		IdentityType:       optionalText(item.IdentityType),
		IdentityCiphertext: item.IdentityCiphertext, IdentityLookup: item.IdentityLookup,
	})
	if err != nil {
		return "", partyWriteError(err)
	}
	if err := insertPartyPhones(ctx, q, id, item.Phones); err != nil {
		return "", err
	}
	return id, nil
}

func partyWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "leasing_party_identity_lookup_key" {
		return platform.AtField(domain.ErrPartyIdentityTaken, "identityNumber")
	}
	return fmt.Errorf("postgres: write party: %w", err)
}

func insertPartyPhones(ctx context.Context, q *queries.Queries, id string, phones []string) error {
	for i, number := range phones {
		err := q.CreatePartyPhone(ctx, queries.CreatePartyPhoneParams{
			PartyID: id, Position: int16(i + 1), Number: number,
		})
		if err != nil {
			return fmt.Errorf("postgres: create party phone: %w", err)
		}
	}
	return nil
}

func (s PartyStore) PartyByID(ctx context.Context, id string) (application.Party, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	return readParty(q.PartyByID(ctx, id))
}

func (s PartyStore) PartyByIdentity(ctx context.Context, lookup []byte) (application.Party, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	row, err := q.PartyByIdentity(ctx, lookup)
	return readParty(queries.PartyByIDRow(row), err)
}

func readParty(row queries.PartyByIDRow, err error) (application.Party, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Party{}, platform.New(domain.ErrPartyNotFound)
	}
	if err != nil {
		return application.Party{}, fmt.Errorf("postgres: read party: %w", err)
	}
	category := domain.PartyCategory(row.Category)
	if !category.Known() {
		return application.Party{}, errors.New("postgres: unknown party category")
	}
	return application.Party{
		ID: row.ID, Category: category, Name: row.Name, Phones: row.Phones, InUse: row.InUse, HasLeases: row.HasLeases,
		PartyDetails: partyDetails(row.BirthDate, row.RegisteredAddress, row.Occupation, row.EmergencyContact),
		IdentityType: row.IdentityType.String, IdentityCiphertext: row.IdentityCiphertext, IdentityLookup: row.IdentityLookup,
	}, nil
}

func (s PartyStore) LockPartyByID(ctx context.Context, id string) (application.Party, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	if _, err := q.LockParty(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return application.Party{}, platform.New(domain.ErrPartyNotFound)
		}
		return application.Party{}, fmt.Errorf("postgres: lock party: %w", err)
	}
	// Read tenant details and references in a fresh snapshot after any preceding writer commits.
	return s.PartyByID(ctx, id)
}

func (s PartyStore) LockPropertyParties(ctx context.Context, ids []string) (map[string]application.Party, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	locked, err := q.LockPropertyParties(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("postgres: lock property parties: %w", err)
	}
	// Read only locked rows, in fresh snapshots after acquiring all locks.
	parties := make(map[string]application.Party, len(locked))
	for _, id := range locked {
		party, err := s.PartyByID(ctx, id)
		if err != nil {
			return nil, err
		}
		// Property creation also saves its result for replay. Keep party details out of it.
		party.PartyDetails = application.PartyDetails{}
		parties[id] = party
	}
	return parties, nil
}

func (s PartyStore) UpdateParty(ctx context.Context, item application.Party) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	err := q.UpdateParty(ctx, queries.UpdatePartyParams{
		ID: item.ID, Category: string(item.Category), Name: item.Name,
		BirthDate: partyBirthDate(item.BirthDate), RegisteredAddress: optionalText(item.RegisteredAddress),
		Occupation: optionalText(item.Occupation), EmergencyContact: optionalText(item.EmergencyContact),
		IdentityType:       optionalText(item.IdentityType),
		IdentityCiphertext: item.IdentityCiphertext, IdentityLookup: item.IdentityLookup,
	})
	if err != nil {
		return partyWriteError(err)
	}
	if err := q.DeletePartyPhones(ctx, item.ID); err != nil {
		return fmt.Errorf("postgres: delete party phones: %w", err)
	}
	return insertPartyPhones(ctx, q, item.ID, item.Phones)
}

func (s PartyStore) DeleteParty(ctx context.Context, id string) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	n, err := q.DeleteParty(ctx, id)
	if err != nil {
		return fmt.Errorf("postgres: delete party: %w", err)
	}
	if n == 0 {
		return platform.New(domain.ErrPartyNotFound)
	}
	return nil
}
