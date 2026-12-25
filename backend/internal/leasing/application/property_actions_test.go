package application

import (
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
		{domain.Managed, []string{"leasing.property.update", "leasing.property.end"}},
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
