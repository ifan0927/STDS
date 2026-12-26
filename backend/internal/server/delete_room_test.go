package server_test

import (
	"context"
	"slices"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

func (sampleRooms) DeleteRoom(context.Context, string) error {
	return nil
}

func (*recordingRooms) DeleteRoom(ctx context.Context, id string) error {
	return sampleRooms{}.DeleteRoom(ctx, id)
}

func deleteRoom(actor, id string) contractRequest {
	return contractRequest{method: "DELETE", path: "/rooms/" + id, actor: actor}
}

func TestLEASE_025_DeleteRoomContract(t *testing.T) {
	item := loadContract(t).spec.Paths.Value("/rooms/{id}")
	if item == nil || item.Delete == nil {
		t.Fatal("missing DELETE /rooms/{id}")
	}
	response := item.Delete.Responses.Value("204")
	if response == nil || len(response.Value.Content) != 0 {
		t.Error("DELETE /rooms/{id} must declare 204 without content")
	}
}

func TestLEASE_025_DeleteRoomPermission(t *testing.T) {
	const action = "leasing.room.delete"
	row, ok := usecase.Matrix()[action]
	if !ok || row.AllActors || !slices.Equal(row.Roles, []usecase.Role{usecase.RoleAdmin}) || row.Audit != usecase.Audited {
		t.Errorf("%s = %+v, want an audited admin-only action", action, row)
	}
}
