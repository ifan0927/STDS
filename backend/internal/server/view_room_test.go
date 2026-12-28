package server_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
)

const leasedRoomID = "00000000-0000-4000-8000-000000000317"

func (sampleRooms) RoomByID(_ context.Context, id string) (leasing.Room, error) {
	status := domain.Rentable
	if id == inactiveID {
		status = domain.RoomInactive
	}
	return leasing.Room{
		ID: id, PropertyID: pendingID, PropertyDisplayName: "河岸", Number: "101", Type: domain.Suite, Status: status,
		HasLeases: id == leasedRoomID,
	}, nil
}

func (*recordingRooms) RoomByID(ctx context.Context, id string) (leasing.Room, error) {
	return sampleRooms{}.RoomByID(ctx, id)
}

func (sampleRooms) UpdateRoomStatus(context.Context, string, domain.RoomStatus) error {
	return nil
}

func (*recordingRooms) UpdateRoomStatus(ctx context.Context, id string, status domain.RoomStatus) error {
	return sampleRooms{}.UpdateRoomStatus(ctx, id, status)
}

func viewRoom(actor, id string) contractRequest {
	return contractRequest{method: "GET", path: "/rooms/" + id, actor: actor}
}

func TestViewRoomPermissionAndMe(t *testing.T) {
	const action = "leasing.room.view"
	if row, ok := usecase.Matrix()[action]; !ok || row.Audit != usecase.NotAudited {
		t.Errorf("%s = %+v (in the matrix: %t), want a read", action, row, ok)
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
