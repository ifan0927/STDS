package application

import (
	"context"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// UserRecord is a person as stored, with what decides their status
// (domain.DeriveUserStatus).
type UserRecord struct {
	ID          string
	Email       string
	DisplayName string
	Active      bool // false once deactivated
	LoggedIn    bool // has logged in at least once, i.e. is linked to a Google account
	Roles       []usecase.Role
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// UserStatus is domain.UserStatus. The api layer may use the domain only
// for its error model (docs/adr/0013), so it names statuses through here.
type UserStatus = domain.UserStatus

// UserSortKey is a column the people list can be sorted by. The store
// accepts only the keys below.
type UserSortKey string

const (
	UserSortEmail       UserSortKey = "email"
	UserSortDisplayName UserSortKey = "displayName"
	UserSortCreatedAt   UserSortKey = "createdAt"
)

// UserSort orders the people list. People who tie are ordered by ID, so
// pages never overlap or skip anyone.
type UserSort struct {
	Key        UserSortKey
	Descending bool
}

// UserFilter selects one page of the people list.
type UserFilter struct {
	// Query matches people whose email or display name contains it,
	// ignoring case. Empty matches everyone. A query with a control
	// character is refused with domain.ErrInvalidRequest at field q, the
	// list parameter.
	Query string
	// Status keeps only people with this status. Empty keeps everyone.
	Status   UserStatus
	Sort     UserSort
	Page     int // 1-based
	PageSize int // at least 1
}

// UserPage is one page of the people list.
type UserPage struct {
	Users []UserRecord
	Total int // people matching the filter, on all pages
}

// UserStore persists the people that administrators manage. Methods use
// the transaction in ctx when there is one. The methods that change a
// person expect one the caller has loaded with LockUserByID.
type UserStore interface {
	ListUsers(ctx context.Context, f UserFilter) (UserPage, error)
	// UserByID fails with domain.ErrUserNotFound when no user has the ID.
	UserByID(ctx context.Context, id string) (UserRecord, error)
	// LockUserByID is UserByID that also locks the user's row until the
	// transaction in ctx ends, so concurrent changes to the same person
	// (including their first login) run one after the other.
	LockUserByID(ctx context.Context, id string) (UserRecord, error)
	// CreateUser adds a person who has not logged in yet, with no roles.
	// It fails with domain.ErrUserEmailTaken when the email is in use.
	CreateUser(ctx context.Context, d domain.UserDetails, now time.Time) (UserRecord, error)
	// UpdateUserDetails overwrites the email and display name. It fails
	// with domain.ErrUserEmailTaken when the email belongs to someone else.
	UpdateUserDetails(ctx context.Context, id string, d domain.UserDetails, now time.Time) error
	DeactivateUser(ctx context.Context, id string, now time.Time) error
	// ReplaceUserRoles makes roles the user's complete role set. Roles the
	// user keeps retain their original grant time.
	ReplaceUserRoles(ctx context.Context, id string, roles []usecase.Role, now time.Time) error
	// RevokeUserSessions ends every session of the user.
	RevokeUserSessions(ctx context.Context, id string, now time.Time) error
	// LockAdmins takes the administrators lock, held until the transaction
	// in ctx ends. Every change that can take someone out of the active
	// administrators takes it, so such changes run one after the other. It
	// fails when ctx has no transaction.
	LockAdmins(ctx context.Context) error
	// CountActiveAdmins counts the active administrators
	// (domain.IsActiveAdmin). Call it only after LockAdmins in the same
	// transaction; see userCases.keepAnAdmin.
	CountActiveAdmins(ctx context.Context) (int, error)
}
