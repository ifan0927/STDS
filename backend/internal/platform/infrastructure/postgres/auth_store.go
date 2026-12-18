package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres/queries"
	"stds/backend/internal/platform/infrastructure/secretbox"
)

// AuthStore implements application.AuthStore.
type AuthStore struct {
	Pool *pgxpool.Pool
	Box  *secretbox.Box // encrypts provider refresh tokens
}

// UpsertLoginUser implements application.AuthStore. It matches by subject
// first; otherwise it claims a pre-created user with this email that has
// no subject yet; otherwise it creates the user. Only a created user takes
// the provider's name. The unique email and subject decide between
// concurrent first logins: the later one finds no row to claim or insert
// and fails.
func (s AuthStore) UpsertLoginUser(ctx context.Context, id application.Identity, now time.Time) (application.User, bool, error) {
	q := s.queries(ctx)
	email := domain.NormalizeEmail(id.Email)
	claimed := false
	userID, err := q.UpdateUserBySubject(ctx, queries.UpdateUserBySubjectParams{
		GoogleSubject: id.Subject, Email: email, Now: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		userID, err = q.ClaimPreCreatedUser(ctx, queries.ClaimPreCreatedUserParams{
			GoogleSubject: id.Subject, Email: email, Now: now,
		})
		claimed = err == nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		userID, err = q.InsertLoginUser(ctx, queries.InsertLoginUserParams{
			Email: email, GoogleSubject: id.Subject, DisplayName: id.Name, Now: now,
		})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		// The email belongs to a user linked to a different Google account,
		// or a concurrent first login linked or created the user first.
		return application.User{}, false, domain.New(domain.ErrLoginFailed)
	}
	if err != nil {
		return application.User{}, false, fmt.Errorf("postgres: upsert login user: %w", err)
	}
	u, err := userByID(ctx, q, userID)
	if err != nil {
		return application.User{}, false, err
	}
	return u, claimed, nil
}

// queries runs on the transaction in ctx, or on the pool.
func (s AuthStore) queries(ctx context.Context) *queries.Queries {
	return queries.New(Conn(ctx, s.Pool))
}

func userByID(ctx context.Context, q *queries.Queries, userID string) (application.User, error) {
	row, err := q.UserWithRoles(ctx, userID)
	if err != nil {
		return application.User{}, fmt.Errorf("postgres: load user: %w", err)
	}
	u := application.User{ID: row.ID, Email: row.Email, Name: row.DisplayName, Active: row.IsActive}
	for _, r := range row.Roles {
		u.Roles = append(u.Roles, usecase.Role(r))
	}
	return u, nil
}

// ClaimAdminBootstrap implements application.AuthStore. The single-row
// table's primary key makes a concurrent claim wait for the first one and
// then do nothing, so at most one transaction ever inserts the row.
func (s AuthStore) ClaimAdminBootstrap(ctx context.Context, userID string, now time.Time) (bool, error) {
	n, err := s.queries(ctx).ClaimAdminBootstrap(ctx, queries.ClaimAdminBootstrapParams{UserID: userID, CompletedAt: now})
	if err != nil {
		return false, fmt.Errorf("postgres: claim admin bootstrap: %w", err)
	}
	return n == 1, nil
}

// GrantRole implements application.AuthStore. Granting a held role is a no-op.
func (s AuthStore) GrantRole(ctx context.Context, userID string, role usecase.Role, now time.Time) error {
	err := s.queries(ctx).GrantRole(ctx, queries.GrantRoleParams{UserID: userID, Role: string(role), GrantedAt: now})
	if err != nil {
		return fmt.Errorf("postgres: grant role: %w", err)
	}
	return nil
}

// QueueFirstLoginEmail implements application.AuthStore.
func (s AuthStore) QueueFirstLoginEmail(ctx context.Context, userID string, now time.Time) error {
	err := s.queries(ctx).QueueEmail(ctx, queries.QueueEmailParams{Kind: "user_first_login", UserID: userID, CreatedAt: now})
	if err != nil {
		return fmt.Errorf("postgres: queue first login email: %w", err)
	}
	return nil
}

// SaveRefreshToken implements application.AuthStore.
func (s AuthStore) SaveRefreshToken(ctx context.Context, userID, token string, now time.Time) error {
	err := s.queries(ctx).SaveRefreshToken(ctx, queries.SaveRefreshTokenParams{
		UserID: userID, RefreshTokenEncrypted: s.Box.Seal([]byte(token)), UpdatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("postgres: save refresh token: %w", err)
	}
	return nil
}

// RefreshToken implements application.AuthStore.
func (s AuthStore) RefreshToken(ctx context.Context, userID string) (string, error) {
	sealed, err := s.queries(ctx).RefreshToken(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("postgres: load refresh token: %w", err)
	}
	plain, err := s.Box.Open(sealed)
	if err != nil {
		return "", fmt.Errorf("postgres: decrypt refresh token: %w", err)
	}
	return string(plain), nil
}

// CreateSession implements application.AuthStore.
func (s AuthStore) CreateSession(ctx context.Context, tokenHash []byte, sess application.Session) error {
	t := sess.Times
	err := s.queries(ctx).CreateSession(ctx, queries.CreateSessionParams{
		TokenHash: tokenHash, UserID: sess.UserID, Provider: string(sess.Provider),
		CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, LastSeenAt: t.LastSeenAt, VerifiedAt: t.VerifiedAt,
	})
	if err != nil {
		return fmt.Errorf("postgres: create session: %w", err)
	}
	return nil
}

// SessionByTokenHash implements application.AuthStore.
func (s AuthStore) SessionByTokenHash(ctx context.Context, tokenHash []byte) (application.Session, application.User, bool, error) {
	q := s.queries(ctx)
	row, err := q.SessionByTokenHash(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Session{}, application.User{}, false, nil
	}
	if err != nil {
		return application.Session{}, application.User{}, false, fmt.Errorf("postgres: load session: %w", err)
	}
	sess := application.Session{
		ID: row.ID, UserID: row.UserID, Provider: application.SessionProvider(row.Provider),
		Times: domain.SessionTimes{
			CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt, LastSeenAt: row.LastSeenAt,
			VerifiedAt: row.VerifiedAt, Revoked: row.RevokedAt != nil,
		},
	}
	u, err := userByID(ctx, q, sess.UserID)
	if err != nil {
		return application.Session{}, application.User{}, false, err
	}
	return sess, u, true, nil
}

// TouchSession implements application.AuthStore.
func (s AuthStore) TouchSession(ctx context.Context, sessionID string, lastSeen, verified time.Time) (bool, error) {
	n, err := s.queries(ctx).TouchSession(ctx, queries.TouchSessionParams{ID: sessionID, LastSeen: lastSeen, Verified: verified})
	if err != nil {
		return false, fmt.Errorf("postgres: touch session: %w", err)
	}
	return n == 1, nil
}

// RevokeSession implements application.AuthStore.
func (s AuthStore) RevokeSession(ctx context.Context, sessionID string, now time.Time) error {
	err := s.queries(ctx).RevokeSession(ctx, queries.RevokeSessionParams{ID: sessionID, RevokedAt: now})
	if err != nil {
		return fmt.Errorf("postgres: revoke session: %w", err)
	}
	return nil
}

// RevokeUserSessions implements application.AuthStore.
func (s AuthStore) RevokeUserSessions(ctx context.Context, userID string, now time.Time) error {
	err := s.queries(ctx).RevokeUserSessions(ctx, queries.RevokeUserSessionsParams{UserID: userID, RevokedAt: now})
	if err != nil {
		return fmt.Errorf("postgres: revoke user sessions: %w", err)
	}
	return nil
}
