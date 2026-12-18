package api

import (
	"context"
	"fmt"
	"strings"

	openapitypes "github.com/oapi-codegen/runtime/types"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

// The defaults of the list parameters. They must equal the defaults in
// api/openapi.yaml; the contract tests check that.
const (
	defaultPage     = 1
	defaultPageSize = 20
	defaultUserSort = apigen.Email
)

// ListUsers returns one page of people.
func (h Handlers) ListUsers(ctx context.Context, req apigen.ListUsersRequestObject) (apigen.ListUsersResponseObject, error) {
	actor, err := ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	list, err := h.App.ListUsers.Execute(ctx, actor, userFilter(req.Params))
	if err != nil {
		return nil, err
	}
	out := apigen.ListUsers200JSONResponse{
		Items: make([]apigen.User, len(list.Users)), Page: list.Page, PageSize: list.PageSize, Total: list.Total,
	}
	for i, u := range list.Users {
		if out.Items[i], err = toUser(u); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// userFilter fills in the defaults of the parameters the request left out.
func userFilter(p apigen.ListUsersParams) application.UserFilter {
	f := application.UserFilter{Page: defaultPage, PageSize: defaultPageSize}
	if p.Page != nil {
		f.Page = *p.Page
	}
	if p.PageSize != nil {
		f.PageSize = *p.PageSize
	}
	sort := defaultUserSort
	if p.Sort != nil {
		sort = *p.Sort
	}
	key, descending := strings.CutPrefix(string(sort), "-")
	f.Sort = application.UserSort{Key: application.UserSortKey(key), Descending: descending}
	if p.Q != nil {
		f.Query = *p.Q
	}
	if p.Status != nil {
		f.Status = application.UserStatus(*p.Status)
	}
	return f
}

// GetUser returns one person.
func (h Handlers) GetUser(ctx context.Context, req apigen.GetUserRequestObject) (apigen.GetUserResponseObject, error) {
	actor, err := ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	user, err := userResult(h.App.ViewUser.Execute(ctx, actor, req.Id.String()))
	if err != nil {
		return nil, err
	}
	return apigen.GetUser200JSONResponse(user), nil
}

// CreateUser adds a person before their first login, at most once per
// Idempotency-Key.
func (h Handlers) CreateUser(ctx context.Context, req apigen.CreateUserRequestObject) (apigen.CreateUserResponseObject, error) {
	actor, err := ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.NewUser{Email: req.Body.Email, DisplayName: req.Body.DisplayName}
	user, err := userResult(h.App.CreateUser.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in))
	if err != nil {
		return nil, err
	}
	return apigen.CreateUser201JSONResponse(user), nil
}

// UpdateUser changes a person's email and display name.
func (h Handlers) UpdateUser(ctx context.Context, req apigen.UpdateUserRequestObject) (apigen.UpdateUserResponseObject, error) {
	actor, err := ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.UserUpdate{ID: req.Id.String(), Email: req.Body.Email, DisplayName: req.Body.DisplayName}
	user, err := userResult(h.App.UpdateUser.Execute(ctx, actor, in))
	if err != nil {
		return nil, err
	}
	return apigen.UpdateUser200JSONResponse(user), nil
}

// DeactivateUser deactivates a person and ends their sessions.
func (h Handlers) DeactivateUser(ctx context.Context, req apigen.DeactivateUserRequestObject) (apigen.DeactivateUserResponseObject, error) {
	actor, err := ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	user, err := userResult(h.App.DeactivateUser.Execute(ctx, actor, req.Id.String()))
	if err != nil {
		return nil, err
	}
	return apigen.DeactivateUser200JSONResponse(user), nil
}

// AssignUserRoles replaces a person's roles.
func (h Handlers) AssignUserRoles(ctx context.Context, req apigen.AssignUserRolesRequestObject) (apigen.AssignUserRolesResponseObject, error) {
	actor, err := ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.RoleAssignment{ID: req.Id.String(), Roles: convertStrings[usecase.Role](req.Body.Roles)}
	user, err := userResult(h.App.AssignRoles.Execute(ctx, actor, in))
	if err != nil {
		return nil, err
	}
	return apigen.AssignUserRoles200JSONResponse(user), nil
}

// ListRoles returns every assignable role with its name.
func (h Handlers) ListRoles(ctx context.Context, _ apigen.ListRolesRequestObject) (apigen.ListRolesResponseObject, error) {
	actor, err := ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := h.App.ListRoles.Execute(ctx, actor, struct{}{})
	if err != nil {
		return nil, err
	}
	out := apigen.ListRoles200JSONResponse{Items: make([]apigen.RoleInfo, len(roles))}
	for i, r := range roles {
		out.Items[i] = apigen.RoleInfo{Code: apigen.Role(r.Code), Name: r.Name}
	}
	return out, nil
}

// userResult converts the result of a use case that returns a person.
func userResult(u application.UserView, err error) (apigen.User, error) {
	if err != nil {
		return apigen.User{}, err
	}
	return toUser(u)
}

func toUser(u application.UserView) (apigen.User, error) {
	var id openapitypes.UUID
	if err := id.UnmarshalText([]byte(u.ID)); err != nil {
		return apigen.User{}, fmt.Errorf("api: user ID is not a UUID: %w", err)
	}
	return apigen.User{
		Id:             id,
		Email:          u.Email,
		DisplayName:    u.DisplayName,
		Status:         apigen.UserStatus(u.Status),
		Roles:          convertStrings[apigen.Role](u.Roles),
		CreatedAt:      u.CreatedAt,
		AllowedActions: convertStrings[apigen.UserAction](u.AllowedActions),
		EmailEditable:  u.EmailEditable,
	}, nil
}
