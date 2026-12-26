package application

import (
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
)

func TestLEASE_013_PropertyActions(t *testing.T) {
	for _, tc := range []struct {
		status domain.PropertyStatus
		want   []string
	}{
		{domain.Managed, []string{"leasing.property.update", "leasing.property.end", "leasing.room.create"}},
		{domain.Ended, []string{"leasing.property.update", "leasing.property.restore"}},
	} {
		for _, role := range []usecase.Role{usecase.RoleLeasingStaff, usecase.RoleAdmin, usecase.RoleScrivenerStaff} {
			actor := usecase.Actor{UserID: "user", Roles: []usecase.Role{role}}
			want := tc.want
			if role == usecase.RoleAdmin {
				want = append(want, "leasing.property.delete")
			}
			if role == usecase.RoleScrivenerStaff {
				want = nil
			}
			got := describeProperty(actor, Property{Status: tc.status}).AllowedActions
			if !slices.Equal(got, want) {
				t.Errorf("%s as %s: actions = %v, want %v", tc.status, role, got, want)
			}
		}
	}
}

// Every role that can read properties can also create rooms. Exercise the
// description directly to check what a role without that permission sees.
func TestLEASE_014_RoomActionPermission(t *testing.T) {
	const create = "leasing.room.create"
	for _, role := range []usecase.Role{usecase.RoleScrivenerStaff, usecase.RoleLeasingStaff} {
		actor := usecase.Actor{UserID: "user", Roles: []usecase.Role{role}}
		for _, status := range []domain.PropertyStatus{domain.Managed, domain.Ended} {
			item := describeProperty(actor, Property{Status: status})
			// Read the same JSON form used for idempotent property creation.
			data, err := json.Marshal(item)
			if err != nil {
				t.Fatal(err)
			}
			var actions struct{ BlockedActions []BlockedAction }
			if err := json.Unmarshal(data, &actions); err != nil {
				t.Fatal(err)
			}
			allowed := slices.Contains(item.AllowedActions, create)
			blocked := slices.ContainsFunc(actions.BlockedActions, func(b BlockedAction) bool { return b.Action == create })
			permitted := role == usecase.RoleLeasingStaff
			if allowed != (permitted && status == domain.Managed) || blocked != (permitted && status == domain.Ended) {
				t.Errorf("%s as %s: room creation allowed = %t, blocked = %t", status, role, allowed, blocked)
			}
		}
	}
}
