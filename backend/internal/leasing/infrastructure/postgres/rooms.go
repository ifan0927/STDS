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
		Number: row.Number, Type: domain.RoomType(row.Type), Floor: row.Floor,
		AreaHundredths: int(row.AreaHundredths), Status: domain.RoomStatus(row.Status), Note: row.Note,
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
	return room, nil
}

// InsertRoom runs after the caller has locked the property. A separate
// statement sees rooms committed while the caller waited for that lock.
func (s RoomStore) InsertRoom(ctx context.Context, in application.NewRoom) (string, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return "", errors.New("postgres: room insert outside a transaction")
	}
	q := queries.New(tx)
	taken, err := q.RoomNumberTaken(ctx, queries.RoomNumberTakenParams{
		PropertyID: in.PropertyID, Number: in.Number,
	})
	if err != nil {
		return "", fmt.Errorf("postgres: check room number: %w", err)
	}
	if taken {
		return "", platform.AtField(domain.ErrRoomNumberTaken, "number")
	}
	var area int64
	if in.AreaHundredths != nil {
		area = int64(*in.AreaHundredths)
	}
	id, err := q.CreateRoom(ctx, queries.CreateRoomParams{
		PropertyID: in.PropertyID, Number: in.Number, Type: in.Type,
		Floor: in.Floor, AreaHundredths: area, Note: in.Note,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "leasing_room_property_id_lower_number_key" {
			return "", platform.AtField(domain.ErrRoomNumberTaken, "number")
		}
		return "", fmt.Errorf("postgres: insert room: %w", err)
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
	return id, nil
}
