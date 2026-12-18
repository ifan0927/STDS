// Package application holds the platform module's use cases.
package application

import (
	"slices"

	"stds/backend/internal/platform/application/usecase"
)

// Service exposes the platform module's use cases.
type Service struct {
	ViewProfile usecase.UseCase[struct{}, Profile]

	// People management, for administrators. Every command returns the
	// person as they are after the change.
	ListUsers      usecase.UseCase[UserFilter, UserList]
	ViewUser       usecase.UseCase[string, UserView] // input: the person's ID
	CreateUser     usecase.UseCase[NewUser, UserView]
	UpdateUser     usecase.UseCase[UserUpdate, UserView]
	DeactivateUser usecase.UseCase[string, UserView] // input: the person's ID
	AssignRoles    usecase.UseCase[RoleAssignment, UserView]
	ListRoles      usecase.UseCase[struct{}, []RoleInfo]
}

// NewService builds the platform use cases. allowedDomains are the Google
// Workspace domains allowed to log in; a person can be created only with
// an email in one of them.
func NewService(deps *usecase.Deps, allowedDomains []string, users UserStore) *Service {
	u := &userCases{store: users, allowedDomains: slices.Clone(allowedDomains)}
	return &Service{
		ViewProfile: usecase.New(deps, usecase.ActionProfileView, usecase.NoAudit[struct{}, Profile](), u.viewProfile),

		ListUsers:      usecase.New(deps, usecase.ActionUserList, usecase.NoAudit[UserFilter, UserList](), u.listUsers),
		ViewUser:       usecase.New(deps, usecase.ActionUserView, usecase.NoAudit[string, UserView](), u.viewUser),
		CreateUser:     usecase.New(deps, usecase.ActionUserCreate, auditUser[NewUser](), u.createUser),
		UpdateUser:     usecase.New(deps, usecase.ActionUserUpdate, auditUser[UserUpdate](), u.updateUser),
		DeactivateUser: usecase.New(deps, usecase.ActionUserDeactivate, auditUser[string](), u.deactivateUser),
		AssignRoles:    usecase.New(deps, usecase.ActionUserAssignRoles, auditUser[RoleAssignment](), u.assignRoles),
		ListRoles:      usecase.New(deps, usecase.ActionRoleList, usecase.NoAudit[struct{}, []RoleInfo](), listRoles),
	}
}
