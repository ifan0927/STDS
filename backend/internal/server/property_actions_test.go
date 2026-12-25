package server_test

import (
	"strings"
	"testing"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

func propertyCommand(actor, id, verb string) contractRequest {
	return contractRequest{method: "POST", path: "/properties/" + id + "/" + verb, actor: actor}
}

func TestLEASE_013_PropertyCommandContract(t *testing.T) {
	spec := loadContract(t).spec
	for _, verb := range []string{"end", "restore"} {
		path := "/properties/{id}/" + verb
		item := spec.Paths.Value(path)
		if item == nil || item.Post == nil {
			t.Errorf("missing POST %s", path)
			continue
		}
		for _, param := range append(item.Parameters, item.Post.Parameters...) {
			if param.Value.In == "header" && strings.EqualFold(param.Value.Name, "Idempotency-Key") {
				t.Errorf("POST %s must not declare an idempotency key", path)
			}
		}
	}
}

func TestLEASE_013_PropertyCommandPermissions(t *testing.T) {
	s := newContractServer(t)
	for _, verb := range []string{"end", "restore"} {
		action := usecase.Action("leasing.property." + verb)
		if usecase.Matrix()[action].Audit != usecase.Audited {
			t.Errorf("%s must be audited", action)
		}
		for _, tc := range []struct {
			actor string
			roles []usecase.Role
			want  bool
		}{
			{asStaff, []usecase.Role{usecase.RoleLeasingStaff}, true},
			{asAdmin, []usecase.Role{usecase.RoleAdmin}, true},
			{activeID + ":scrivener_staff", []usecase.Role{usecase.RoleScrivenerStaff}, false},
			{pendingID + ":", nil, false},
		} {
			t.Run(verb+"/"+tc.actor, func(t *testing.T) {
				actor := usecase.Actor{UserID: activeID, Roles: tc.roles}
				if usecase.Allowed(actor, action) != tc.want {
					t.Errorf("%s for %v: want allowed = %t", action, tc.roles, tc.want)
				}
				if !tc.want {
					req, rec := s.send(propertyCommand(tc.actor, pendingID, verb))
					loadContract(t).validate(t, req, rec)
					checkRefusal(t, rec, 403, domain.ErrForbidden, false)
				}
			})
		}
	}
}
