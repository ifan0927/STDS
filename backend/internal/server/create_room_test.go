package server_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/application/usecase"
)

func (sampleRooms) InsertRoom(context.Context, leasing.NewRoom) (string, error) {
	return activeID, nil
}

func (*recordingRooms) InsertRoom(ctx context.Context, in leasing.NewRoom) (string, error) {
	return sampleRooms{}.InsertRoom(ctx, in)
}

const oneRoomRent = `[{"cycle":"monthly","monthlyRent":8000,"billingHalfMonths":2}]`

func createRoom(actor, key, propertyID, number, kind string) contractRequest {
	body, _ := json.Marshal(map[string]any{
		"propertyId": propertyID, "number": number, "type": kind, "hasMeter": true, "rents": json.RawMessage(oneRoomRent),
	})
	return contractRequest{method: "POST", path: "/rooms", actor: actor, idempotencyKey: key, body: string(body)}
}

func TestLEASE_017_CreateRoomPermissionAndMe(t *testing.T) {
	const action = "leasing.room.create"
	if usecase.Matrix()[action].Audit != usecase.Audited {
		t.Errorf("%s must be audited", action)
	}
	s := newContractServer(t)
	for _, tc := range []struct {
		actor string
		want  bool
	}{
		{asAdmin, true},
		{asStaff, true},
		{activeID + ":scrivener_staff", false},
		{pendingID + ":", false},
	} {
		_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: tc.actor})
		var me apigen.Me
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil || slices.Contains(me.AllowedActions, action) != tc.want {
			t.Errorf("/me as %s = %d %s, want %s present = %t", tc.actor, rec.Code, rec.Body, action, tc.want)
		}
	}
}
