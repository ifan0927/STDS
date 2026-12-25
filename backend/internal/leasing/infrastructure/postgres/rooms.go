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
