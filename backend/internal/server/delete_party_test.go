package server_test

import (
	"slices"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

func deleteParty(actor, id string) contractRequest {
	return contractRequest{method: "DELETE", path: "/parties/" + id, actor: actor}
}

func wantEmptyDelete(t *testing.T, body []byte) {
	t.Helper()
	if len(body) != 0 {
		t.Errorf("DELETE response body = %q, want empty", body)
	}
}

func TestLEASE_007_DeletePartyPermission(t *testing.T) {
	const action = "leasing.party.delete"
	row, ok := usecase.Matrix()[action]
	if !ok || row.AllActors || !slices.Equal(row.Roles, []usecase.Role{usecase.RoleAdmin}) || row.Audit != usecase.Audited {
		t.Errorf("%s = %+v, want an audited admin-only action", action, row)
	}
	for _, tc := range []struct {
		name  string
		roles []usecase.Role
		want  bool
	}{
		{"admin", []usecase.Role{usecase.RoleAdmin}, true},
		{"leasing_staff", []usecase.Role{usecase.RoleLeasingStaff}, false},
		{"scrivener_staff", []usecase.Role{usecase.RoleScrivenerStaff}, false},
		{"no role", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor := usecase.Actor{UserID: activeID, Roles: tc.roles}
			if usecase.Allowed(actor, action) != tc.want {
				t.Errorf("%s for %v: want allowed = %t", action, tc.roles, tc.want)
			}
		})
	}
}
