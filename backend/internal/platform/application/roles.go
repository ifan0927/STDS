package application

import (
	"context"

	"stds/backend/internal/platform/application/usecase"
)

// RoleInfo is a role and the name people see for it.
type RoleInfo struct {
	Code usecase.Role
	Name string
}

// roleNames are the display names of the roles (docs/adr/0015). A test
// checks that every role has one.
var roleNames = map[usecase.Role]string{
	usecase.RoleAdmin:          "管理員",
	usecase.RoleScrivenerStaff: "代書員工",
	usecase.RoleLeasingStaff:   "租賃員工",
}

// listRoles returns every assignable role, in the order of usecase.Roles.
func listRoles(context.Context, usecase.Call, struct{}) ([]RoleInfo, error) {
	roles := usecase.Roles()
	out := make([]RoleInfo, len(roles))
	for i, r := range roles {
		out[i] = RoleInfo{Code: r, Name: roleNames[r]}
	}
	return out, nil
}
