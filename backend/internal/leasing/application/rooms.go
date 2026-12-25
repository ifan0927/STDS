package application

import (
	"context"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type RoomFilter struct {
	Page, PageSize int
	// PropertyID limits the list to one property; empty lists every property.
	PropertyID string
	// Query matches any part of the room number, ignoring case; empty matches all.
	Query string
}

type RoomListItem struct {
	ID, PropertyID, PropertyDisplayName string
	Number                              string
	Type                                domain.RoomType
	Floor                               string // empty when not filled in
	AreaHundredths                      int    // 0.01 ping; 0 when not filled in
	Status                              domain.RoomStatus
	AllowedActions                      []string
}

type RoomPage struct {
	Items []RoomListItem
	Total int
}

type RoomStore interface {
	ListRooms(context.Context, RoomFilter) (RoomPage, error)
}

type roomCases struct {
	store RoomStore
}

func (r roomCases) listRooms(ctx context.Context, _ usecase.Call, f RoomFilter) (RoomPage, error) {
	if platform.HasControlCharacter(f.Query) {
		return RoomPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
	}
	page, err := r.store.ListRooms(ctx, f)
	if err != nil {
		return RoomPage{}, err
	}
	for i := range page.Items {
		page.Items[i].AllowedActions = []string{}
	}
	return page, nil
}
