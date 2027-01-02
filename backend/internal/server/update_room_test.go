package server_test

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/application/usecase"
)

func (sampleRooms) RoomPropertyID(context.Context, string) (string, error) {
	return pendingID, nil
}

func (s sampleRooms) LockRoomByID(ctx context.Context, id string) (leasing.Room, error) {
	return s.RoomByID(ctx, id)
}

func (sampleRooms) UpdateRoom(context.Context, leasing.Room) error {
	return nil
}

func (*recordingRooms) RoomPropertyID(ctx context.Context, id string) (string, error) {
	return sampleRooms{}.RoomPropertyID(ctx, id)
}

func (*recordingRooms) LockRoomByID(ctx context.Context, id string) (leasing.Room, error) {
	return sampleRooms{}.LockRoomByID(ctx, id)
}

func (*recordingRooms) UpdateRoom(ctx context.Context, room leasing.Room) error {
	return sampleRooms{}.UpdateRoom(ctx, room)
}

func updateRoom(actor, id, number string) contractRequest {
	body, _ := json.Marshal(map[string]any{"number": number, "type": "suite", "hasMeter": true, "rents": json.RawMessage(oneRoomRent)})
	return contractRequest{method: "PUT", path: "/rooms/" + id, actor: actor, body: string(body)}
}

func roomUpdateWith(t *testing.T, r contractRequest, fields map[string]any) contractRequest {
	t.Helper()
	var input map[string]any
	if err := json.Unmarshal([]byte(r.body), &input); err != nil {
		t.Fatal(err)
	}
	maps.Copy(input, fields)
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	r.body = string(data)
	return r
}

func TestLEASE_016_UpdateRoomPermissionAndMe(t *testing.T) {
	const action = "leasing.room.update"
	if row, ok := usecase.Matrix()[action]; !ok || row.Audit != usecase.Audited {
		t.Errorf("want an audited %s in the permission matrix", action)
	}
	s := newContractServer(t)
	for _, tc := range []struct {
		actor string
		roles []usecase.Role
		want  bool
	}{
		{asAdmin, []usecase.Role{usecase.RoleAdmin}, true},
		{asStaff, []usecase.Role{usecase.RoleLeasingStaff}, true},
		{activeID + ":scrivener_staff", []usecase.Role{usecase.RoleScrivenerStaff}, false},
		{pendingID + ":", nil, false},
	} {
		if usecase.Allowed(usecase.Actor{UserID: activeID, Roles: tc.roles}, action) != tc.want {
			t.Errorf("%s for %v: want allowed = %t", action, tc.roles, tc.want)
		}
		_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: tc.actor})
		var me apigen.Me
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil || slices.Contains(me.AllowedActions, action) != tc.want {
			t.Errorf("/me as %s = %d %s, want %s present = %t", tc.actor, rec.Code, rec.Body, action, tc.want)
		}
	}
}

func TestUpdateRoomValidation(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct {
		name, key   string
		value       any
		field, code string
	}{
		{"LEASE-017 blank number", "number", " 　 ", "number", "leasing.room_number_required"},
		{"LEASE-018 unknown type", "type", "studio", "type", "platform.invalid_request"},
		{"LEASE-019 invalid floor", "floor", "B\x001", "floor", "leasing.room_floor_invalid"},
		{"LEASE-021 fractional due", "rents", []any{rentInput("annual", 8001, 23)},
			"rents[0].billingHalfMonths", "leasing.room_rent_due_not_whole"},
		{"LEASE-022 long note", "note", strings.Repeat("字", 2001), "note", "leasing.room_note_too_long"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := roomUpdateWith(t, updateRoom(asStaff, activeID, "101"), map[string]any{tc.key: tc.value})
			req, rec := newContractServer(t).send(r)
			c.validate(t, req, rec)
			p := decodeProblem(t, rec)
			if rec.Code != 422 || p.Code != tc.code || p.Errors == nil || len(*p.Errors) != 1 ||
				(*p.Errors)[0].Field != tc.field || (*p.Errors)[0].Code != tc.code {
				t.Errorf("got %d %s, want 422 %s on %s", rec.Code, rec.Body, tc.code, tc.field)
			}
		})
	}
}
