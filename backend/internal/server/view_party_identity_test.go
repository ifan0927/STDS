package server_test

import (
	"slices"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

const viewIdentityAction = "leasing.party.view_identity"

func TestLEASE_027_ViewIdentityPermission(t *testing.T) {
	if usecase.Matrix()[viewIdentityAction].Audit != usecase.Audited {
		t.Errorf("%s must be audited", viewIdentityAction)
	}
	for _, tc := range []struct {
		name  string
		roles []usecase.Role
		want  bool
	}{
		{"leasing_staff", []usecase.Role{usecase.RoleLeasingStaff}, true},
		{"admin", []usecase.Role{usecase.RoleAdmin}, true},
		{"scrivener_staff", []usecase.Role{usecase.RoleScrivenerStaff}, false},
		{"no_role", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor := usecase.Actor{UserID: activeID, Roles: tc.roles}
			if usecase.Allowed(actor, viewIdentityAction) != tc.want {
				t.Errorf("want %s allowed = %t", viewIdentityAction, tc.want)
			}
		})
	}
}

func TestLEASE_027_ViewIdentityContract(t *testing.T) {
	path := loadContract(t).spec.Paths.Value("/parties/{id}/identity-number")
	if path == nil || path.Get == nil {
		t.Fatal("missing GET /parties/{id}/identity-number")
	}
	for _, param := range slices.Concat(path.Parameters, path.Get.Parameters) {
		p := param.Value
		if p.In == "query" || (p.In == "path" && p.Name != "id") {
			t.Errorf("only the party ID belongs in the URL, got %s parameter %s", p.In, p.Name)
		}
	}
	ok := path.Get.Responses.Status(200)
	if ok == nil || ok.Value.Content["application/json"] == nil || ok.Value.Content["application/json"].Schema == nil {
		t.Fatal("missing JSON schema for 200 response")
	}
	schema := ok.Value.Content["application/json"].Schema.Value
	for _, field := range []string{"identityNumber", "allowedActions"} {
		if schema.Properties[field] == nil || !slices.Contains(schema.Required, field) {
			t.Errorf("missing required response field %s", field)
		}
	}
}
