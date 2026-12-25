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

type RoomRent struct {
	Cycle                          domain.RentCycle
	MonthlyRent, BillingHalfMonths int
	AmountDue                      int // computed per period, not stored
}

type Room struct {
	ID, PropertyID, PropertyDisplayName string
	Number                              string
	Type                                domain.RoomType
	Floor                               string // empty when not filled in
	AreaHundredths                      int    // 0.01 ping; 0 when not filled in
	Status                              domain.RoomStatus
	Rents                               []RoomRent // annual, semiannual, quarterly, then monthly
	Facilities                          []Facility // by name, inactive ones included
	Note                                string     // empty when not filled in
	AllowedActions                      []string
}

type RoomStore interface {
	ListRooms(context.Context, RoomFilter) (RoomPage, error)
	RoomByID(context.Context, string) (Room, error)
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

func (r roomCases) viewRoom(ctx context.Context, _ usecase.Call, id string) (Room, error) {
	room, err := r.store.RoomByID(ctx, id)
	if err != nil {
		return Room{}, err
	}
	for i := range room.Rents {
		rent := &room.Rents[i]
		if rent.AmountDue, err = domain.AmountDue(rent.MonthlyRent, rent.BillingHalfMonths); err != nil {
			return Room{}, err
		}
	}
	room.AllowedActions = []string{}
	return room, nil
}
