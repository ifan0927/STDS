package postgres

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres/queries"
)

// UserStore implements application.UserStore.
type UserStore struct {
	Pool *pgxpool.Pool
}

// userSortColumns maps each sort key to the ORDER BY branch of ListUsers.
var userSortColumns = map[application.UserSortKey]string{
	application.UserSortEmail:       "email",
	application.UserSortDisplayName: "display_name",
	application.UserSortCreatedAt:   "created_at",
}

// ListUsers implements application.UserStore.
func (s UserStore) ListUsers(ctx context.Context, f application.UserFilter) (application.UserPage, error) {
	column, ok := userSortColumns[f.Sort.Key]
	if !ok || f.Page < 1 || f.PageSize < 1 {
		return application.UserPage{}, errors.New("postgres: list users: invalid sort key or page")
	}
	q := s.queries(ctx)
	pattern, status := likePattern(f.Query), string(f.Status)
	rows, err := q.ListUsers(ctx, queries.ListUsersParams{
		Pattern: pattern, Status: status, SortKey: column, Descending: f.Sort.Descending,
		PageSize: int64(f.PageSize), RowOffset: rowOffset(f.Page, f.PageSize),
	})
	if err != nil {
		return application.UserPage{}, fmt.Errorf("postgres: list users: %w", err)
	}
	total, err := q.CountUsers(ctx, queries.CountUsersParams{Pattern: pattern, Status: status})
	if err != nil {
		return application.UserPage{}, fmt.Errorf("postgres: count users: %w", err)
	}
	page := application.UserPage{Users: make([]application.UserRecord, len(rows)), Total: int(total)}
	for i, row := range rows {
		page.Users[i] = userRecord(queries.UserByIDRow(row))
	}
	return page, nil
}

// rowOffset returns how many rows come before page. It saturates rather
// than overflow into a negative offset, which PostgreSQL would reject: a
// page that far out is simply empty.
func rowOffset(page, pageSize int) int64 {
	if int64(page-1) > math.MaxInt64/int64(pageSize) {
		return math.MaxInt64
	}
	return int64(page-1) * int64(pageSize)
}

// likePattern returns a LIKE pattern that matches values containing q, with
// the LIKE wildcards and the escape character in q taken literally. It
// returns "" for an empty q, which ListUsers reads as no search.
func likePattern(q string) string {
	if q == "" {
		return ""
	}
	escape := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + escape.Replace(q) + "%"
}

// UserByID implements application.UserStore.
func (s UserStore) UserByID(ctx context.Context, id string) (application.UserRecord, error) {
	row, err := s.queries(ctx).UserByID(ctx, id)
	if err != nil {
		return application.UserRecord{}, userLoadError(err)
	}
	return userRecord(row), nil
}

// LockUserByID implements application.UserStore. It locks the row first
// and reads the person in a second statement; do not merge the two. Under
// READ COMMITTED, a statement that waits for the lock re-reads the locked
// row once it is free, but reads the roles from the snapshot it took
// before waiting, so it would return the roles from before the previous
// holder's change. The second statement takes its snapshot after the lock
// is held and sees everything the previous holder committed.
func (s UserStore) LockUserByID(ctx context.Context, id string) (application.UserRecord, error) {
	if _, err := s.queries(ctx).LockUser(ctx, id); err != nil {
		return application.UserRecord{}, userLoadError(err)
	}
	return s.UserByID(ctx, id)
}

// userLoadError reports a missing user, or an ID that is not a UUID and
// so names no user, as domain.ErrUserNotFound.
func userLoadError(err error) error {
	var pgErr *pgconn.PgError
	if errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &pgErr) && pgErr.Code == "22P02") {
		return domain.New(domain.ErrUserNotFound)
	}
	return fmt.Errorf("postgres: load user: %w", err)
}

// CreateUser implements application.UserStore.
func (s UserStore) CreateUser(ctx context.Context, d domain.UserDetails, now time.Time) (application.UserRecord, error) {
	q := s.queries(ctx)
	id, err := q.CreateUser(ctx, queries.CreateUserParams{Email: d.Email, DisplayName: d.DisplayName, Now: now})
	if err != nil {
		return application.UserRecord{}, userWriteError("create user", err)
	}
	return s.UserByID(ctx, id)
}

// UpdateUserDetails implements application.UserStore.
func (s UserStore) UpdateUserDetails(ctx context.Context, id string, d domain.UserDetails, now time.Time) error {
	err := s.queries(ctx).UpdateUserDetails(ctx, queries.UpdateUserDetailsParams{
		ID: id, Email: d.Email, DisplayName: d.DisplayName, Now: now,
	})
	if err != nil {
		return userWriteError("update user", err)
	}
	return nil
}

// userWriteError reports a taken email as domain.ErrUserEmailTaken.
func userWriteError(op string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "platform_user_email_key" {
		return domain.AtField(domain.ErrUserEmailTaken, "email")
	}
	return fmt.Errorf("postgres: %s: %w", op, err)
}

// DeactivateUser implements application.UserStore.
func (s UserStore) DeactivateUser(ctx context.Context, id string, now time.Time) error {
	if err := s.queries(ctx).DeactivateUser(ctx, queries.DeactivateUserParams{ID: id, Now: now}); err != nil {
		return fmt.Errorf("postgres: deactivate user: %w", err)
	}
	return nil
}

// ReplaceUserRoles implements application.UserStore.
func (s UserStore) ReplaceUserRoles(ctx context.Context, id string, roles []usecase.Role, now time.Time) error {
	names := make([]string, 0, len(roles)) // never nil: a NULL array would remove nothing
	for _, r := range roles {
		names = append(names, string(r))
	}
	q := s.queries(ctx)
	if err := q.RemoveRolesExcept(ctx, queries.RemoveRolesExceptParams{UserID: id, Roles: names}); err != nil {
		return fmt.Errorf("postgres: remove roles: %w", err)
	}
	if err := q.GrantRoles(ctx, queries.GrantRolesParams{UserID: id, Roles: names, GrantedAt: now}); err != nil {
		return fmt.Errorf("postgres: grant roles: %w", err)
	}
	return nil
}

// RevokeUserSessions implements application.UserStore.
func (s UserStore) RevokeUserSessions(ctx context.Context, id string, now time.Time) error {
	err := s.queries(ctx).RevokeUserSessions(ctx, queries.RevokeUserSessionsParams{UserID: id, RevokedAt: now})
	if err != nil {
		return fmt.Errorf("postgres: revoke user sessions: %w", err)
	}
	return nil
}

// LockAdmins implements application.UserStore with a transaction-level
// advisory lock on a fixed key (queries/users.sql lists the keys).
// PostgreSQL releases it when the transaction ends, however it ends.
//
// Row locks cannot do this job. The changes to serialize are those that
// shrink the set of active administrators, and they lock different rows;
// locking every administrator's row as well would still miss people who
// become administrators meanwhile, and would make unrelated changes to
// those people wait. One lock that stands for the set is enough.
func (s UserStore) LockAdmins(ctx context.Context) error {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	if !ok {
		// Outside a transaction the lock would end with the statement.
		return errors.New("postgres: admins locked outside a transaction")
	}
	if err := queries.New(tx).LockAdmins(ctx); err != nil {
		return fmt.Errorf("postgres: lock admins: %w", err)
	}
	return nil
}

// CountActiveAdmins implements application.UserStore.
func (s UserStore) CountActiveAdmins(ctx context.Context) (int, error) {
	n, err := s.queries(ctx).CountActiveAdmins(ctx, string(usecase.RoleAdmin))
	if err != nil {
		return 0, fmt.Errorf("postgres: count active admins: %w", err)
	}
	return int(n), nil
}

// queries runs on the transaction in ctx, or on the pool.
func (s UserStore) queries(ctx context.Context) *queries.Queries {
	return queries.New(Conn(ctx, s.Pool))
}

// userRecord converts a row of UserByID. ListUsers selects the same
// columns, so its rows convert to queries.UserByIDRow.
func userRecord(row queries.UserByIDRow) application.UserRecord {
	u := application.UserRecord{
		ID: row.ID, Email: row.Email, DisplayName: row.DisplayName, Active: row.IsActive, LoggedIn: row.LoggedIn,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	for _, r := range row.Roles {
		u.Roles = append(u.Roles, usecase.Role(r))
	}
	return u
}
