package application

import (
	"context"
	"time"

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
	HasLeases                           bool // non-voided leases
	HasVoidedLeases                     bool
	AllowedActions                      []string
	BlockedActions                      []BlockedAction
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

type VoidedLease struct {
	TenantName, VoidedByName, Reason string
	StartDate, EndDate, VoidedAt     time.Time
}

type Room struct {
	ID, PropertyID, PropertyDisplayName string
	Number                              string
	Type                                domain.RoomType
	HasMeter                            bool
	Floor                               string // empty when not filled in
	AreaHundredths                      int    // 0.01 ping; 0 when not filled in
	Status                              domain.RoomStatus
	Rents                               []RoomRent // annual, semiannual, quarterly, then monthly
	Facilities                          []Facility // by name, inactive ones included
	Note                                string     // empty when not filled in
	HasLeases                           bool       // non-voided leases
	VoidedLeases                        []VoidedLease
	AllowedActions                      []string
	BlockedActions                      []BlockedAction
}

type NewRoom struct {
	PropertyID string
	RoomFields
}

type RoomUpdate struct {
	ID string
	RoomFields
}

type RoomFields struct {
	Number, Type string
	HasMeter     bool
	// Preserve the idempotency hash of requests made before these fields existed.
	Floor, Note    string        `json:",omitempty"`
	AreaHundredths *int          `json:",omitempty"`
	Rents          []NewRoomRent `json:",omitempty"`
	FacilityIDs    []string      `json:",omitempty"`
}

type NewRoomRent struct {
	Cycle                          string
	MonthlyRent, BillingHalfMonths int
}

type RoomStore interface {
	InsertRoom(context.Context, NewRoom) (string, error)
	ListRooms(context.Context, RoomFilter) (RoomPage, error)
	RoomByID(context.Context, string) (Room, error)
	RoomRentsByID(context.Context, string) ([]domain.RoomRent, error)
	RoomPropertyID(context.Context, string) (string, error)
	LockRoomByID(context.Context, string) (Room, error)
	UpdateRoom(context.Context, Room) error
	UpdateRoomStatus(context.Context, string, domain.RoomStatus) error
	DeleteRoom(context.Context, string) error
}

type roomCases struct {
	store      RoomStore
	properties PropertyStore
}

var roomStatusActions = map[domain.RoomStatus]usecase.Action{
	domain.RoomInactive: usecase.ActionRoomDeactivate,
	domain.Rentable:     usecase.ActionRoomRestore,
}

func roomActions(actor usecase.Actor, status domain.RoomStatus, hasLeases, hasVoidedLeases bool) ([]string, []BlockedAction) {
	actions := []string{}
	blocked := []BlockedAction{}
	add := func(action usecase.Action, conflict *platform.Error) {
		if !usecase.Allowed(actor, action) {
			return
		}
		if conflict == nil {
			actions = append(actions, string(action))
		} else if conflict.Code != domain.ErrRoomState {
			blocked = append(blocked, BlockedAction{Action: string(action), Reason: conflict.Code.Message()})
		}
	}
	add(usecase.ActionRoomUpdate, nil)
	for _, next := range []domain.RoomStatus{domain.RoomInactive, domain.Rentable} {
		add(roomStatusActions[next], domain.ValidateRoomTransition(next, status.CanTransitionTo(next), hasLeases))
	}
	add(usecase.ActionRoomDelete, domain.ValidateRoomDeletion(hasLeases || hasVoidedLeases))
	return actions, blocked
}

func (r roomCases) listRooms(ctx context.Context, c usecase.Call, f RoomFilter) (RoomPage, error) {
	if platform.HasControlCharacter(f.Query) {
		return RoomPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
	}
	page, err := r.store.ListRooms(ctx, f)
	if err != nil {
		return RoomPage{}, err
	}
	for i := range page.Items {
		item := &page.Items[i]
		item.AllowedActions, item.BlockedActions = roomActions(c.Actor, item.Status, item.HasLeases, item.HasVoidedLeases)
	}
	return page, nil
}

func (in *RoomFields) validate() error {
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
	return errs.OrNil()
}

func (r roomCases) createRoom(ctx context.Context, c usecase.Call, in NewRoom) (Room, error) {
	if err := in.validate(); err != nil {
		return Room{}, err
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
	if _, err := r.roomFacilities(ctx, in.FacilityIDs, nil); err != nil {
		return Room{}, err
	}
	id, err := r.store.InsertRoom(ctx, in)
	if err != nil {
		return Room{}, err
	}
	return r.loadRoom(ctx, c.Actor, id)
}

func (r roomCases) updateRoom(ctx context.Context, c usecase.Call, in RoomUpdate) (Room, error) {
	if err := in.validate(); err != nil {
		return Room{}, err
	}
	// Only the immutable property ID is safe to read before locking.
	propertyID, err := r.store.RoomPropertyID(ctx, in.ID)
	if err != nil {
		return Room{}, err
	}
	if _, err := r.properties.LockPropertyStatusByID(ctx, propertyID); err != nil {
		if errs := platform.AsErrors(err); len(errs) == 1 && errs[0].Code == domain.ErrPropertyNotFound {
			return Room{}, platform.New(domain.ErrRoomNotFound)
		}
		return Room{}, err
	}
	room, err := r.store.LockRoomByID(ctx, in.ID)
	if err != nil {
		return Room{}, err
	}
	room.Facilities, err = r.roomFacilities(ctx, in.FacilityIDs, room.Facilities)
	if err != nil {
		return Room{}, err
	}
	room.Number, room.Type = in.Number, domain.RoomType(in.Type)
	room.HasMeter = in.HasMeter
	room.Floor, room.Note, room.AreaHundredths = in.Floor, in.Note, 0
	if in.AreaHundredths != nil {
		room.AreaHundredths = *in.AreaHundredths
	}
	room.Rents = make([]RoomRent, len(in.Rents))
	for i, rent := range in.Rents {
		room.Rents[i] = RoomRent{
			Cycle: domain.RentCycle(rent.Cycle), MonthlyRent: rent.MonthlyRent, BillingHalfMonths: rent.BillingHalfMonths,
		}
	}
	if err := r.store.UpdateRoom(ctx, room); err != nil {
		return Room{}, err
	}
	return r.loadRoom(ctx, c.Actor, room.ID)
}

func (r roomCases) roomFacilities(ctx context.Context, ids []string, current []Facility) ([]Facility, error) {
	facilities, err := r.properties.LockPropertyFacilities(ctx, ids)
	if err != nil {
		return nil, err
	}
	errs := validateFacilities(ids, current, facilities, domain.ValidateRoomFacility)
	return facilities, errs.OrNil()
}

func (r roomCases) deactivateRoom(ctx context.Context, c usecase.Call, id string) (Room, error) {
	return r.changeRoomStatus(ctx, c, id, domain.RoomInactive)
}

func (r roomCases) restoreRoom(ctx context.Context, c usecase.Call, id string) (Room, error) {
	return r.changeRoomStatus(ctx, c, id, domain.Rentable)
}

func (r roomCases) changeRoomStatus(ctx context.Context, c usecase.Call, id string, next domain.RoomStatus) (Room, error) {
	room, err := r.store.LockRoomByID(ctx, id)
	if err != nil {
		return Room{}, err
	}
	if err := domain.ValidateRoomTransition(next, room.Status.CanTransitionTo(next), room.HasLeases); err != nil {
		return Room{}, err
	}
	if err := r.store.UpdateRoomStatus(ctx, room.ID, next); err != nil {
		return Room{}, err
	}
	room.Status = next
	return describeRoom(c.Actor, room)
}

func (r roomCases) deleteRoom(ctx context.Context, _ usecase.Call, id string) (struct{}, error) {
	room, err := r.store.LockRoomByID(ctx, id)
	if err != nil {
		return struct{}{}, err
	}
	if err := domain.ValidateRoomDeletion(room.HasLeases || len(room.VoidedLeases) > 0); err != nil {
		return struct{}{}, err
	}
	return struct{}{}, r.store.DeleteRoom(ctx, id)
}

func (r roomCases) viewRoom(ctx context.Context, c usecase.Call, id string) (Room, error) {
	return r.loadRoom(ctx, c.Actor, id)
}

func (r roomCases) loadRoom(ctx context.Context, actor usecase.Actor, id string) (Room, error) {
	room, err := r.store.RoomByID(ctx, id)
	if err != nil {
		return Room{}, err
	}
	return describeRoom(actor, room)
}

func describeRoom(actor usecase.Actor, room Room) (Room, error) {
	for i := range room.Rents {
		rent := &room.Rents[i]
		amount, err := domain.AmountDue(rent.MonthlyRent, rent.BillingHalfMonths)
		if err != nil {
			return Room{}, err
		}
		rent.AmountDue = amount
	}
	room.AllowedActions, room.BlockedActions = roomActions(actor, room.Status, room.HasLeases, len(room.VoidedLeases) > 0)
	return room, nil
}
