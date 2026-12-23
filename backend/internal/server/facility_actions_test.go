package server_test

import (
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

func TestLEASE_002_NoFacilityDelete(t *testing.T) {
	for path, item := range loadContract(t).spec.Paths.Map() {
		if path != "/facilities" && !strings.HasPrefix(path, "/facilities/") {
			continue
		}
		for method, op := range item.Operations() {
			if method == "DELETE" || strings.Contains(strings.ToLower(path+" "+op.OperationID), "delete") {
				t.Errorf("unexpected facility deletion: %s %s (%s)", method, path, op.OperationID)
			}
		}
	}
	for action := range usecase.Matrix() {
		if verb, ok := strings.CutPrefix(string(action), "leasing.facility."); ok &&
			!slices.Contains([]string{"list", "create", "rename", "deactivate", "restore"}, verb) {
			t.Errorf("unexpected facility action %s", action)
		}
	}
}

func TestLEASE_002_FacilityPermissions(t *testing.T) {
	for _, verb := range []string{"rename", "deactivate", "restore"} {
		action := usecase.Action("leasing.facility." + verb)
		if usecase.Matrix()[action].Audit != usecase.Audited {
			t.Errorf("%s must be audited", action)
		}
		for _, role := range usecase.Roles() {
			actor := usecase.Actor{UserID: activeID, Roles: []usecase.Role{role}}
			want := role == usecase.RoleLeasingStaff || role == usecase.RoleAdmin
			if usecase.Allowed(actor, action) != want {
				t.Errorf("%s allowed for %s, want %t", action, role, want)
			}
		}
	}
}
