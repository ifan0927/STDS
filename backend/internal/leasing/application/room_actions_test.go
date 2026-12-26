package application

import (
	"context"
	"slices"
	"testing"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
)

type roomActionStore struct {
	RoomStore
	status domain.RoomStatus
}

func (s roomActionStore) ListRooms(context.Context, RoomFilter) (RoomPage, error) {
	return RoomPage{Items: []RoomListItem{{Status: s.status}}, Total: 1}, nil
}

func (s roomActionStore) RoomByID(context.Context, string) (Room, error) {
	return Room{Status: s.status}, nil
}

// Exercise the action filter directly even for actors denied at the HTTP boundary.
func TestLEASE_016_RoomUpdateActions(t *testing.T) {
	for _, status := range []domain.RoomStatus{domain.Rentable, domain.RoomInactive} {
		next := "leasing.room.deactivate"
		if status == domain.RoomInactive {
			next = "leasing.room.restore"
		}
		r := roomCases{store: roomActionStore{status: status}}
		for _, tc := range []struct {
			roles []usecase.Role
			want  []string
		}{
			{[]usecase.Role{usecase.RoleAdmin}, []string{"leasing.room.update", next, "leasing.room.delete"}},
			{[]usecase.Role{usecase.RoleLeasingStaff}, []string{"leasing.room.update", next}},
			{[]usecase.Role{usecase.RoleScrivenerStaff}, nil},
			{nil, nil},
		} {
			call := usecase.Call{Actor: usecase.Actor{UserID: "user", Roles: tc.roles}}
			page, err := r.listRooms(t.Context(), call, RoomFilter{Page: 1, PageSize: 20})
			if err != nil || len(page.Items) != 1 {
				t.Fatalf("list = %+v, %v", page, err)
			}
			room, err := r.viewRoom(t.Context(), call, "room")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(page.Items[0].AllowedActions, tc.want) || !slices.Equal(room.AllowedActions, tc.want) {
				t.Errorf("%s as %v: list %v, view %v, want %v", status, tc.roles, page.Items[0].AllowedActions, room.AllowedActions, tc.want)
			}
		}
	}
}
