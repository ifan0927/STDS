package application

import (
	"context"
	"slices"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// UserView is a person as an administrator sees them, with what the
// administrator may do to them now. The frontend shows commands and the
// email field only from AllowedActions and EmailEditable; it never derives
// the rules itself.
type UserView struct {
	ID          string
	Email       string
	DisplayName string
	Status      UserStatus
	Roles       []usecase.Role
	CreatedAt   time.Time
	// AllowedActions are the command actions on this person that the rules
	// and the actor's roles allow now: ActionUserUpdate,
	// ActionUserDeactivate, ActionUserAssignRoles.
	AllowedActions []usecase.Action
	// EmailEditable says whether an update may change the email, not only
	// the display name.
	EmailEditable bool
}

// UserList is one page of the people list.
type UserList struct {
	Users    []UserView
	Page     int
	PageSize int
	Total    int // people matching the filter, on all pages
}

// NewUser is what an administrator enters to add a person before their
// first login.
type NewUser struct {
	Email       string
	DisplayName string
}

// UserUpdate replaces a person's email and display name.
type UserUpdate struct {
	ID          string
	Email       string
	DisplayName string
}

// RoleAssignment replaces a person's roles with Roles, the complete set.
type RoleAssignment struct {
	ID    string
	Roles []usecase.Role
}

// userCases holds the bodies of the profile and people management use
// cases.
type userCases struct {
	store          UserStore
	allowedDomains []string
}

// auditUser audits a command on a person, with the person as the target.
func auditUser[In any]() usecase.Audit[In, UserView] {
	return usecase.AuditTarget(func(_ In, out UserView) (string, string) { return "user", out.ID })
}

func (u *userCases) listUsers(ctx context.Context, c usecase.Call, f UserFilter) (UserList, error) {
	// Checked here rather than in the contract so that the one definition
	// of a control character, the domain's, applies. The store could not
	// run such a search: PostgreSQL rejects NUL in text.
	if domain.HasControlCharacter(f.Query) {
		return UserList{}, domain.AtField(domain.ErrInvalidRequest, "q")
	}
	page, err := u.store.ListUsers(ctx, f)
	if err != nil {
		return UserList{}, err
	}
	out := UserList{Users: make([]UserView, len(page.Users)), Page: f.Page, PageSize: f.PageSize, Total: page.Total}
	for i, r := range page.Users {
		out.Users[i] = describeUser(c.Actor, r)
	}
	return out, nil
}

func (u *userCases) viewUser(ctx context.Context, c usecase.Call, id string) (UserView, error) {
	r, err := u.store.UserByID(ctx, id)
	if err != nil {
		return UserView{}, err
	}
	return describeUser(c.Actor, r), nil
}

func (u *userCases) createUser(ctx context.Context, c usecase.Call, in NewUser) (UserView, error) {
	details, err := domain.ValidateNewUser(domain.UserDetails{Email: in.Email, DisplayName: in.DisplayName}, u.allowedDomains)
	if err != nil {
		return UserView{}, err
	}
	r, err := u.store.CreateUser(ctx, details, c.Now)
	if err != nil {
		return UserView{}, err
	}
	return describeUser(c.Actor, r), nil
}

func (u *userCases) updateUser(ctx context.Context, c usecase.Call, in UserUpdate) (UserView, error) {
	r, err := u.store.LockUserByID(ctx, in.ID)
	if err != nil {
		return UserView{}, err
	}
	current := domain.UserDetails{Email: r.Email, DisplayName: r.DisplayName}
	next := domain.UserDetails{Email: in.Email, DisplayName: in.DisplayName}
	details, err := domain.ValidateUserUpdate(statusOf(r), current, next, u.allowedDomains)
	if err != nil {
		return UserView{}, err
	}
	if err := u.store.UpdateUserDetails(ctx, r.ID, details, c.Now); err != nil {
		return UserView{}, err
	}
	return u.viewUser(ctx, c, r.ID)
}

// deactivateUser also ends the person's sessions, so they are logged out
// at once rather than at their next account check.
func (u *userCases) deactivateUser(ctx context.Context, c usecase.Call, id string) (UserView, error) {
	r, err := u.store.LockUserByID(ctx, id)
	if err != nil {
		return UserView{}, err
	}
	if err := domain.CheckDeactivation(targetOf(c.Actor, r)); err != nil {
		return UserView{}, err
	}
	if domain.IsActiveAdmin(statusOf(r), roleCodes(r.Roles)) {
		if err := u.keepAnAdmin(ctx); err != nil {
			return UserView{}, err
		}
	}
	if err := u.store.DeactivateUser(ctx, r.ID, c.Now); err != nil {
		return UserView{}, err
	}
	if err := u.store.RevokeUserSessions(ctx, r.ID, c.Now); err != nil {
		return UserView{}, err
	}
	return u.viewUser(ctx, c, r.ID)
}

func (u *userCases) assignRoles(ctx context.Context, c usecase.Call, in RoleAssignment) (UserView, error) {
	r, err := u.store.LockUserByID(ctx, in.ID)
	if err != nil {
		return UserView{}, err
	}
	current := roleCodes(r.Roles)
	roles, err := domain.ValidateRoleAssignment(targetOf(c.Actor, r), current, roleCodes(in.Roles), roleCodes(usecase.Roles()))
	if err != nil {
		return UserView{}, err
	}
	if domain.IsActiveAdmin(statusOf(r), current) && !domain.IsActiveAdmin(statusOf(r), roles) {
		if err := u.keepAnAdmin(ctx); err != nil {
			return UserView{}, err
		}
	}
	if err := u.store.ReplaceUserRoles(ctx, r.ID, toRoles(roles), c.Now); err != nil {
		return UserView{}, err
	}
	return u.viewUser(ctx, c, r.ID)
}

// keepAnAdmin is called, with the person's row locked, before a change
// takes that person out of the active administrators. It refuses the
// change unless another active administrator remains.
//
// Two such changes at once, say two administrators removing each other's
// admin role, lock different rows, so each would count the other as still
// an administrator and both would pass. Every such change therefore takes
// the same lock first and counts only once it holds it; the count then
// includes what the previous holder committed. Counting before locking
// would bring the race back. Changes that cannot take anyone out of the
// active administrators do not take the lock, so they never wait for it.
// A change locks its own person before this lock and no one after it, so
// the two kinds of lock cannot deadlock.
func (u *userCases) keepAnAdmin(ctx context.Context) error {
	if err := u.store.LockAdmins(ctx); err != nil {
		return err
	}
	n, err := u.store.CountActiveAdmins(ctx)
	if err != nil {
		return err
	}
	return domain.CheckAdminsRemain(n - 1) // n includes the person
}

// userCommandActions maps the commands of domain.AvailableUserCommands to
// the actions that run them. Changing the email has no action of its own:
// it is part of ActionUserUpdate and shows as UserView.EmailEditable.
//
//exhaustive:ignore
var userCommandActions = map[domain.UserCommand]usecase.Action{
	domain.UserCommandUpdate:      usecase.ActionUserUpdate,
	domain.UserCommandDeactivate:  usecase.ActionUserDeactivate,
	domain.UserCommandAssignRoles: usecase.ActionUserAssignRoles,
}

// describeUser returns r as actor sees it: the commands the rules allow on
// r, kept only if actor's roles allow their actions.
func describeUser(actor usecase.Actor, r UserRecord) UserView {
	v := UserView{
		ID: r.ID, Email: r.Email, DisplayName: r.DisplayName, Status: statusOf(r), Roles: r.Roles, CreatedAt: r.CreatedAt,
		AllowedActions: []usecase.Action{},
	}
	commands := domain.AvailableUserCommands(targetOf(actor, r))
	for _, cmd := range commands {
		if action, ok := userCommandActions[cmd]; ok && usecase.Allowed(actor, action) {
			v.AllowedActions = append(v.AllowedActions, action)
		}
	}
	v.EmailEditable = slices.Contains(commands, domain.UserCommandChangeEmail) && usecase.Allowed(actor, usecase.ActionUserUpdate)
	return v
}

func statusOf(r UserRecord) UserStatus { return domain.DeriveUserStatus(r.Active, r.LoggedIn) }

func targetOf(actor usecase.Actor, r UserRecord) domain.UserTarget {
	return domain.UserTarget{Status: statusOf(r), Self: r.ID == actor.UserID}
}

func roleCodes(roles []usecase.Role) []string {
	out := make([]string, len(roles))
	for i, r := range roles {
		out[i] = string(r)
	}
	return out
}

func toRoles(codes []string) []usecase.Role {
	out := make([]usecase.Role, len(codes))
	for i, c := range codes {
		out[i] = usecase.Role(c)
	}
	return out
}
