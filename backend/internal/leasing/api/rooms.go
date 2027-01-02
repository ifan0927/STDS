package api

import (
	"context"
	"fmt"

	"github.com/oapi-codegen/runtime/types"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application/usecase"
)

func (h LeasingHandlers) ListRooms(ctx context.Context, req apigen.ListRoomsRequestObject) (apigen.ListRoomsResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	f := application.RoomFilter{Page: valueOr(p.Page, 1), PageSize: valueOr(p.PageSize, 20), Query: valueOr(p.Q, "")}
	if p.PropertyId != nil {
		f.PropertyID = p.PropertyId.String()
	}
	page, err := h.App.ListRooms.Execute(ctx, actor, f)
	if err != nil {
		return nil, err
	}
	out := apigen.ListRooms200JSONResponse{
		Items: make([]apigen.RoomListItem, len(page.Items)), Total: page.Total, Page: f.Page, PageSize: f.PageSize,
	}
	for i, row := range page.Items {
		item := &out.Items[i]
		if err := item.Id.UnmarshalText([]byte(row.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid room ID: %w", err)
		}
		if err := item.PropertyId.UnmarshalText([]byte(row.PropertyID)); err != nil {
			return nil, fmt.Errorf("api: invalid property ID: %w", err)
		}
		item.PropertyDisplayName = row.PropertyDisplayName
		item.Number = row.Number
		item.Type = apigen.RoomType(row.Type)
		item.Floor = row.Floor
		if row.AreaHundredths > 0 {
			item.AreaHundredths = &row.AreaHundredths
		}
		item.Status = apigen.RoomStatus(row.Status)
		item.AllowedActions = row.AllowedActions
		item.BlockedActions = toBlockedActions(row.BlockedActions)
	}
	return out, nil
}

func (h LeasingHandlers) CreateRoom(ctx context.Context, req apigen.CreateRoomRequestObject) (apigen.CreateRoomResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.NewRoom{
		PropertyID: req.Body.PropertyId.String(),
		RoomFields: roomFields(apigen.RoomUpdate{
			Number: req.Body.Number, Type: req.Body.Type, HasMeter: req.Body.HasMeter, Floor: req.Body.Floor,
			AreaHundredths: req.Body.AreaHundredths, Note: req.Body.Note, Rents: req.Body.Rents,
			FacilityIds: req.Body.FacilityIds,
		}),
	}
	row, err := h.App.CreateRoom.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	item, err := toRoom(row)
	if err != nil {
		return nil, err
	}
	return apigen.CreateRoom201JSONResponse(item), nil
}

func roomFields(body apigen.RoomUpdate) application.RoomFields {
	in := application.RoomFields{
		Number: body.Number, Type: string(body.Type), HasMeter: body.HasMeter, Floor: valueOr(body.Floor, ""),
		AreaHundredths: body.AreaHundredths, Note: valueOr(body.Note, ""),
	}
	for _, rent := range valueOr(body.Rents, nil) {
		in.Rents = append(in.Rents, application.NewRoomRent{
			Cycle: string(rent.Cycle), MonthlyRent: rent.MonthlyRent, BillingHalfMonths: rent.BillingHalfMonths,
		})
	}
	for _, id := range valueOr(body.FacilityIds, nil) {
		in.FacilityIDs = append(in.FacilityIDs, id.String())
	}
	return in
}

func (h LeasingHandlers) UpdateRoom(ctx context.Context, req apigen.UpdateRoomRequestObject) (apigen.UpdateRoomResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.RoomUpdate{ID: req.Id.String(), RoomFields: roomFields(*req.Body)}
	row, err := h.App.UpdateRoom.Execute(ctx, actor, in)
	if err != nil {
		return nil, err
	}
	item, err := toRoom(row)
	if err != nil {
		return nil, err
	}
	return apigen.UpdateRoom200JSONResponse(item), nil
}

func (h LeasingHandlers) GetRoom(ctx context.Context, req apigen.GetRoomRequestObject) (apigen.GetRoomResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	row, err := h.App.ViewRoom.Execute(ctx, actor, req.Id.String())
	if err != nil {
		return nil, err
	}
	item, err := toRoom(row)
	if err != nil {
		return nil, err
	}
	return apigen.GetRoom200JSONResponse(item), nil
}

func (h LeasingHandlers) DeleteRoom(ctx context.Context, req apigen.DeleteRoomRequestObject) (apigen.DeleteRoomResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.App.DeleteRoom.Execute(ctx, actor, req.Id.String()); err != nil {
		return nil, err
	}
	return apigen.DeleteRoom204Response{}, nil
}

func (h LeasingHandlers) DeactivateRoom(ctx context.Context, req apigen.DeactivateRoomRequestObject) (apigen.DeactivateRoomResponseObject, error) {
	item, err := changeRoomStatus(ctx, h.App.DeactivateRoom, req.Id.String())
	return apigen.DeactivateRoom200JSONResponse{ChangedRoomJSONResponse: item}, err
}

func (h LeasingHandlers) RestoreRoom(ctx context.Context, req apigen.RestoreRoomRequestObject) (apigen.RestoreRoomResponseObject, error) {
	item, err := changeRoomStatus(ctx, h.App.RestoreRoom, req.Id.String())
	return apigen.RestoreRoom200JSONResponse{ChangedRoomJSONResponse: item}, err
}

func changeRoomStatus(ctx context.Context, op usecase.UseCase[string, application.Room], id string) (apigen.ChangedRoomJSONResponse, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return apigen.ChangedRoomJSONResponse{}, err
	}
	row, err := op.Execute(ctx, actor, id)
	if err != nil {
		return apigen.ChangedRoomJSONResponse{}, err
	}
	item, err := toRoom(row)
	return apigen.ChangedRoomJSONResponse(item), err
}

func toRoom(row application.Room) (apigen.Room, error) {
	out := apigen.Room{
		PropertyDisplayName: row.PropertyDisplayName, Number: row.Number, Type: apigen.RoomType(row.Type),
		HasMeter: row.HasMeter, Floor: row.Floor, Status: apigen.RoomStatus(row.Status), Note: row.Note,
		Rents:          make([]apigen.RoomRent, len(row.Rents)),
		Facilities:     make([]apigen.PropertyFacility, len(row.Facilities)),
		VoidedLeases:   make([]apigen.VoidedLease, len(row.VoidedLeases)),
		AllowedActions: row.AllowedActions,
		BlockedActions: toBlockedActions(row.BlockedActions),
	}
	if err := out.Id.UnmarshalText([]byte(row.ID)); err != nil {
		return out, fmt.Errorf("api: invalid room ID: %w", err)
	}
	if err := out.PropertyId.UnmarshalText([]byte(row.PropertyID)); err != nil {
		return out, fmt.Errorf("api: invalid property ID: %w", err)
	}
	if row.AreaHundredths > 0 {
		out.AreaHundredths = &row.AreaHundredths
	}
	for i, lease := range row.VoidedLeases {
		out.VoidedLeases[i] = apigen.VoidedLease{
			TenantName: lease.TenantName, StartDate: types.Date{Time: lease.StartDate}, EndDate: types.Date{Time: lease.EndDate},
			VoidedByName: lease.VoidedByName, VoidedAt: lease.VoidedAt, Reason: lease.Reason,
		}
	}
	for i, rent := range row.Rents {
		out.Rents[i] = apigen.RoomRent{
			Cycle: apigen.RentCycle(rent.Cycle), MonthlyRent: rent.MonthlyRent,
			BillingHalfMonths: rent.BillingHalfMonths, AmountDue: rent.AmountDue,
		}
	}
	for i, f := range row.Facilities {
		item := &out.Facilities[i]
		if err := item.Id.UnmarshalText([]byte(f.ID)); err != nil {
			return out, fmt.Errorf("api: invalid room facility ID: %w", err)
		}
		item.Name, item.Status = f.Name, apigen.FacilityStatus(f.Status)
	}
	return out, nil
}
