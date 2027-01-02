package postgres

import (
	"context"
	"encoding/json"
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

type RoomStore struct {
	Pool *pgxpool.Pool
}

func (s RoomStore) ListRooms(ctx context.Context, f application.RoomFilter) (application.RoomPage, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	rows, err := q.ListRooms(ctx, queries.ListRoomsParams{
		PropertyID: f.PropertyID, Query: f.Query,
		PageSize: int64(f.PageSize), RowOffset: int64(f.Page-1) * int64(f.PageSize),
	})
	if err != nil {
		return application.RoomPage{}, fmt.Errorf("postgres: list rooms: %w", err)
	}
	total, err := q.CountRooms(ctx, queries.CountRoomsParams{PropertyID: f.PropertyID, Query: f.Query})
	if err != nil {
		return application.RoomPage{}, fmt.Errorf("postgres: count rooms: %w", err)
	}
	page := application.RoomPage{Items: make([]application.RoomListItem, len(rows)), Total: int(total)}
	for i, row := range rows {
		kind, status := domain.RoomType(row.Type), domain.RoomStatus(row.Status)
		if !kind.Known() || !status.Known() {
			return application.RoomPage{}, errors.New("postgres: unknown room type or status")
		}
		page.Items[i] = application.RoomListItem{
			ID: row.ID, PropertyID: row.PropertyID, PropertyDisplayName: row.PropertyDisplayName,
			Number: row.Number, Type: kind, Floor: row.Floor, AreaHundredths: int(row.AreaHundredths), Status: status,
			HasLeases: row.HasLeases, HasVoidedLeases: row.HasVoidedLeases,
		}
	}
	return page, nil
}

func (s RoomStore) RoomByID(ctx context.Context, id string) (application.Room, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	row, err := q.RoomByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Room{}, platform.New(domain.ErrRoomNotFound)
	}
	if err != nil {
		return application.Room{}, fmt.Errorf("postgres: read room: %w", err)
	}
	room := application.Room{
		ID: row.ID, PropertyID: row.PropertyID, PropertyDisplayName: row.PropertyDisplayName,
		Number: row.Number, Type: domain.RoomType(row.Type), HasMeter: row.HasMeter, Floor: row.Floor,
		AreaHundredths: int(row.AreaHundredths), Status: domain.RoomStatus(row.Status), Note: row.Note,
		HasLeases: row.HasLeases,
	}
	if !room.Type.Known() || !room.Status.Known() {
		return application.Room{}, errors.New("postgres: unknown room type or status")
	}
	if err := json.Unmarshal(row.Rents, &room.Rents); err != nil {
		return application.Room{}, fmt.Errorf("postgres: read room rents: %w", err)
	}
	for _, rent := range room.Rents {
		if !rent.Cycle.Known() {
			return application.Room{}, errors.New("postgres: unknown rent cycle")
		}
	}
	if err := json.Unmarshal(row.Facilities, &room.Facilities); err != nil {
		return application.Room{}, fmt.Errorf("postgres: read room facilities: %w", err)
	}
	for _, f := range room.Facilities {
		if !domain.Known(f.Category, f.Status) {
			return application.Room{}, errors.New("postgres: unknown facility category or status")
		}
	}
	var history []struct {
		TenantName, VoidedByName, Reason string
		StartDate, EndDate               pgtype.Date
		VoidedAt                         time.Time
	}
	if err := json.Unmarshal(row.VoidedLeases, &history); err != nil {
		return application.Room{}, fmt.Errorf("postgres: read voided leases: %w", err)
	}
	for _, l := range history {
		room.VoidedLeases = append(room.VoidedLeases, application.VoidedLease{
			TenantName: l.TenantName, StartDate: l.StartDate.Time, EndDate: l.EndDate.Time,
			VoidedByName: l.VoidedByName, VoidedAt: l.VoidedAt.UTC(), Reason: l.Reason,
		})
	}
	return room, nil
}

func (s RoomStore) RoomPropertyID(ctx context.Context, id string) (string, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	propertyID, err := q.RoomPropertyID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", platform.New(domain.ErrRoomNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("postgres: read room property: %w", err)
	}
	return propertyID, nil
}

func (s RoomStore) LockRoomByID(ctx context.Context, id string) (application.Room, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	if _, err := q.LockRoom(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return application.Room{}, platform.New(domain.ErrRoomNotFound)
		}
		return application.Room{}, fmt.Errorf("postgres: lock room: %w", err)
	}
	// A separate statement sees leases committed while waiting for the room lock.
	return s.RoomByID(ctx, id)
}

// Check in a separate statement after locking the property to see concurrent writes.
func (s RoomStore) checkRoomNumber(ctx context.Context, propertyID, number, excludeID string) (*queries.Queries, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return nil, errors.New("postgres: room write outside a transaction")
	}
	q := queries.New(tx)
	taken, err := q.RoomNumberTaken(ctx, queries.RoomNumberTakenParams{
		PropertyID: propertyID, Number: number, ExcludeID: excludeID,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: check room number: %w", err)
	}
	if taken {
		return nil, platform.AtField(domain.ErrRoomNumberTaken, "number")
	}
	return q, nil
}

func roomWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "leasing_room_property_id_lower_number_key" {
		return platform.AtField(domain.ErrRoomNumberTaken, "number")
	}
	return fmt.Errorf("postgres: write room: %w", err)
}

func (s RoomStore) InsertRoom(ctx context.Context, in application.NewRoom) (string, error) {
	q, err := s.checkRoomNumber(ctx, in.PropertyID, in.Number, "")
	if err != nil {
		return "", err
	}
	var area int64
	if in.AreaHundredths != nil {
		area = int64(*in.AreaHundredths)
	}
	id, err := q.CreateRoom(ctx, queries.CreateRoomParams{
		PropertyID: in.PropertyID, Number: in.Number, Type: in.Type, HasMeter: in.HasMeter,
		Floor: in.Floor, AreaHundredths: area, Note: in.Note,
	})
	if err != nil {
		return "", roomWriteError(err)
	}
	for _, rent := range in.Rents {
		err := q.CreateRoomRent(ctx, queries.CreateRoomRentParams{
			RoomID: id, Cycle: rent.Cycle,
			MonthlyRent: int64(rent.MonthlyRent), BillingHalfMonths: int64(rent.BillingHalfMonths),
		})
		if err != nil {
			return "", fmt.Errorf("postgres: insert room rent: %w", err)
		}
	}
	if len(in.FacilityIDs) > 0 {
		if err := replaceRoomFacilities(ctx, q, id, in.FacilityIDs); err != nil {
			return "", err
		}
	}
	return id, nil
}

func (s RoomStore) UpdateRoom(ctx context.Context, room application.Room) error {
	q, err := s.checkRoomNumber(ctx, room.PropertyID, room.Number, room.ID)
	if err != nil {
		return err
	}
	err = q.UpdateRoom(ctx, queries.UpdateRoomParams{
		ID: room.ID, Number: room.Number, Type: string(room.Type), HasMeter: room.HasMeter,
		Floor: room.Floor, AreaHundredths: int64(room.AreaHundredths), Note: room.Note,
	})
	if err != nil {
		return roomWriteError(err)
	}
	rents := queries.ReplaceRoomRentsParams{RoomID: room.ID}
	for _, rent := range room.Rents {
		rents.Cycles = append(rents.Cycles, string(rent.Cycle))
		rents.Amounts = append(rents.Amounts, int64(rent.MonthlyRent))
		rents.Halves = append(rents.Halves, int64(rent.BillingHalfMonths))
	}
	if err := q.ReplaceRoomRents(ctx, rents); err != nil {
		return fmt.Errorf("postgres: replace room rents: %w", err)
	}
	ids := make([]string, len(room.Facilities))
	for i, f := range room.Facilities {
		ids[i] = f.ID
	}
	return replaceRoomFacilities(ctx, q, room.ID, ids)
}

func (s RoomStore) UpdateRoomStatus(ctx context.Context, id string, status domain.RoomStatus) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	if err := q.UpdateRoomStatus(ctx, queries.UpdateRoomStatusParams{ID: id, Status: string(status)}); err != nil {
		return fmt.Errorf("postgres: update room status: %w", err)
	}
	return nil
}

func (s RoomStore) DeleteRoom(ctx context.Context, id string) error {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	n, err := q.DeleteRoom(ctx, id)
	if err != nil {
		return fmt.Errorf("postgres: delete room: %w", err)
	}
	if n == 0 {
		return platform.New(domain.ErrRoomNotFound)
	}
	return nil
}

func replaceRoomFacilities(ctx context.Context, q *queries.Queries, id string, ids []string) error {
	if err := q.ReplaceRoomFacilities(ctx, queries.ReplaceRoomFacilitiesParams{RoomID: id, Ids: ids}); err != nil {
		return fmt.Errorf("postgres: replace room facilities: %w", err)
	}
	return nil
}

func (s RoomStore) RoomRentsByID(ctx context.Context, id string) ([]domain.RoomRent, error) {
	rows, err := queries.New(postgres.Conn(ctx, s.Pool)).RoomRentsByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("postgres: read room prices: %w", err)
	}
	if len(rows) == 0 {
		return nil, platform.New(domain.ErrRoomNotFound)
	}
	var prices []domain.RoomRent
	for _, row := range rows {
		if !row.Cycle.Valid {
			continue // LEFT JOIN on a room without prices
		}
		cycle := domain.RentCycle(row.Cycle.String)
		if !cycle.Known() {
			return nil, errors.New("postgres: unknown rent cycle")
		}
		prices = append(prices, domain.RoomRent{
			Cycle: cycle, MonthlyRent: int(row.MonthlyRent.Int32), BillingHalfMonths: int(row.BillingHalfMonths.Int32),
		})
	}
	return prices, nil
}
