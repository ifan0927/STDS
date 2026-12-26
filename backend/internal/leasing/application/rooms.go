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

type NewRoom struct {
	PropertyID, Number, Type string
	// Preserve the idempotency hash of requests made before these fields existed.
	Floor, Note    string        `json:",omitempty"`
	AreaHundredths *int          `json:",omitempty"`
	Rents          []NewRoomRent `json:",omitempty"`
}

type NewRoomRent struct {
	Cycle                          string
	MonthlyRent, BillingHalfMonths int
}

type RoomStore interface {
	InsertRoom(context.Context, NewRoom) (string, error)
	ListRooms(context.Context, RoomFilter) (RoomPage, error)
	RoomByID(context.Context, string) (Room, error)
}

type roomCases struct {
	store      RoomStore
	properties PropertyStore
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

func (r roomCases) createRoom(ctx context.Context, _ usecase.Call, in NewRoom) (Room, error) {
	var err error
	in.Number, err = domain.ValidateNewRoom(in.Number, domain.RoomType(in.Type))
	errs := platform.AsErrors(err)
	var floorErr, areaErr, noteErr *platform.Error
	in.Floor, floorErr = domain.ValidateRoomFloor(in.Floor)
	if in.AreaHundredths != nil {
		areaErr = domain.ValidateRoomAreaHundredths(*in.AreaHundredths)
	}
	in.Note, noteErr = domain.ValidateRoomNote(in.Note)
	for _, fieldErr := range []*platform.Error{floorErr, areaErr, noteErr} {
		if fieldErr != nil {
			errs = append(errs, fieldErr)
		}
	}
	rents := make([]domain.RoomRent, len(in.Rents))
	for i, rent := range in.Rents {
		rents[i] = domain.RoomRent{
			Cycle: domain.RentCycle(rent.Cycle), MonthlyRent: rent.MonthlyRent, BillingHalfMonths: rent.BillingHalfMonths,
		}
	}
	errs = append(errs, platform.AsErrors(domain.ValidateRoomRents(rents))...)
	if len(errs) > 0 {
		return Room{}, errs
	}
	// Serialize creation with other creates, management changes and deletion.
	status, err := r.properties.LockPropertyStatusByID(ctx, in.PropertyID)
	if err != nil {
		if errs := platform.AsErrors(err); len(errs) == 1 && errs[0].Code == domain.ErrPropertyNotFound {
			return Room{}, platform.AtField(domain.ErrRoomPropertyUnknown, "propertyId")
		}
		return Room{}, err
	}
	if status == domain.Ended {
		return Room{}, platform.AtField(domain.ErrRoomPropertyEnded, "propertyId")
	}
	id, err := r.store.InsertRoom(ctx, in)
	if err != nil {
		return Room{}, err
	}
	return r.loadRoom(ctx, id)
}

func (r roomCases) viewRoom(ctx context.Context, _ usecase.Call, id string) (Room, error) {
	return r.loadRoom(ctx, id)
}

func (r roomCases) loadRoom(ctx context.Context, id string) (Room, error) {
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
