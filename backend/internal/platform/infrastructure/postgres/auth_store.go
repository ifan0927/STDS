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
	"stds/backend/internal/platform/infrastructure/secretbox"
)

// AuthStore implements application.AuthStore.
type AuthStore struct {
	Pool *pgxpool.Pool
	Box  *secretbox.Box // encrypts provider refresh tokens
}

// UpsertLoginUser implements application.AuthStore.
func (s AuthStore) UpsertLoginUser(ctx context.Context, id application.Identity, now time.Time) (application.User, error) {
	db := Conn(ctx, s.Pool)
	email := domain.NormalizeEmail(id.Email)
	var userID string
	// Match by subject first; otherwise claim a pre-created user with this
	// email that has no subject yet; otherwise create the user.
	err := db.QueryRow(ctx, `
		UPDATE platform_user SET display_name = $2, email = $3, updated_at = $4
		WHERE google_subject = $1
		RETURNING id`, id.Subject, id.Name, email, now).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = db.QueryRow(ctx, `
			INSERT INTO platform_user (email, google_subject, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4)
			ON CONFLICT (email) DO UPDATE
				SET google_subject = EXCLUDED.google_subject,
				    display_name   = EXCLUDED.display_name,
				    updated_at     = EXCLUDED.updated_at
				WHERE platform_user.google_subject IS NULL
			RETURNING id`, email, id.Subject, id.Name, now).Scan(&userID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		// The email belongs to a user linked to a different Google account.
		return application.User{}, domain.New(domain.ErrLoginFailed)
	}
	if err != nil {
		return application.User{}, fmt.Errorf("postgres: upsert login user: %w", err)
	}
	return s.userByID(ctx, db, userID)
}

func (s AuthStore) userByID(ctx context.Context, db DBTX, userID string) (application.User, error) {
	var u application.User
	var roles []string
	err := db.QueryRow(ctx, `
		SELECT u.id, u.email, u.display_name, u.is_active,
		       coalesce(array_agg(r.role ORDER BY r.role) FILTER (WHERE r.role IS NOT NULL), '{}')
		FROM platform_user u
		LEFT JOIN platform_user_role r ON r.user_id = u.id
		WHERE u.id = $1
		GROUP BY u.id`, userID).Scan(&u.ID, &u.Email, &u.Name, &u.Active, &roles)
	if err != nil {
		return application.User{}, fmt.Errorf("postgres: load user: %w", err)
	}
	for _, r := range roles {
		u.Roles = append(u.Roles, usecase.Role(r))
	}
	return u, nil
}

// ClaimAdminBootstrap implements application.AuthStore. The single-row
// table's primary key makes a concurrent claim wait for the first one and
// then do nothing, so at most one transaction ever inserts the row.
func (s AuthStore) ClaimAdminBootstrap(ctx context.Context, userID string, now time.Time) (bool, error) {
	tag, err := Conn(ctx, s.Pool).Exec(ctx, `
		INSERT INTO platform_admin_bootstrap (user_id, completed_at) VALUES ($1, $2)
		ON CONFLICT (singleton) DO NOTHING`, userID, now)
	if err != nil {
		return false, fmt.Errorf("postgres: claim admin bootstrap: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// GrantRole implements application.AuthStore. Granting a held role is a no-op.
func (s AuthStore) GrantRole(ctx context.Context, userID string, role usecase.Role, now time.Time) error {
	_, err := Conn(ctx, s.Pool).Exec(ctx, `
		INSERT INTO platform_user_role (user_id, role, granted_at) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, role) DO NOTHING`, userID, string(role), now)
	if err != nil {
		return fmt.Errorf("postgres: grant role: %w", err)
	}
	return nil
}

// SaveRefreshToken implements application.AuthStore.
func (s AuthStore) SaveRefreshToken(ctx context.Context, userID, token string, now time.Time) error {
	_, err := Conn(ctx, s.Pool).Exec(ctx, `
		INSERT INTO platform_google_token (user_id, refresh_token_encrypted, updated_at) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE
			SET refresh_token_encrypted = EXCLUDED.refresh_token_encrypted, updated_at = EXCLUDED.updated_at`,
		userID, s.Box.Seal([]byte(token)), now)
	if err != nil {
		return fmt.Errorf("postgres: save refresh token: %w", err)
	}
	return nil
}

// RefreshToken implements application.AuthStore.
func (s AuthStore) RefreshToken(ctx context.Context, userID string) (string, error) {
	var sealed []byte
	err := Conn(ctx, s.Pool).QueryRow(ctx,
		`SELECT refresh_token_encrypted FROM platform_google_token WHERE user_id = $1`, userID).Scan(&sealed)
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
	_, err := Conn(ctx, s.Pool).Exec(ctx, `
		INSERT INTO platform_session (token_hash, user_id, provider, created_at, expires_at, last_seen_at, verified_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		tokenHash, sess.UserID, string(sess.Provider), t.CreatedAt, t.ExpiresAt, t.LastSeenAt, t.VerifiedAt)
	if err != nil {
		return fmt.Errorf("postgres: create session: %w", err)
	}
	return nil
}

// SessionByTokenHash implements application.AuthStore.
func (s AuthStore) SessionByTokenHash(ctx context.Context, tokenHash []byte) (application.Session, application.User, bool, error) {
	db := Conn(ctx, s.Pool)
	var sess application.Session
	var provider string
	var revokedAt *time.Time
	err := db.QueryRow(ctx, `
		SELECT id, user_id, provider, created_at, expires_at, last_seen_at, verified_at, revoked_at
		FROM platform_session WHERE token_hash = $1`, tokenHash).Scan(
		&sess.ID, &sess.UserID, &provider, &sess.Times.CreatedAt, &sess.Times.ExpiresAt,
		&sess.Times.LastSeenAt, &sess.Times.VerifiedAt, &revokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Session{}, application.User{}, false, nil
	}
	if err != nil {
		return application.Session{}, application.User{}, false, fmt.Errorf("postgres: load session: %w", err)
	}
	sess.Provider = application.SessionProvider(provider)
	sess.Times.Revoked = revokedAt != nil
	u, err := s.userByID(ctx, db, sess.UserID)
	if err != nil {
		return application.Session{}, application.User{}, false, err
	}
	return sess, u, true, nil
}

// TouchSession implements application.AuthStore.
func (s AuthStore) TouchSession(ctx context.Context, sessionID string, lastSeen, verified time.Time) (bool, error) {
	tag, err := Conn(ctx, s.Pool).Exec(ctx, `
		UPDATE platform_session
		SET last_seen_at = GREATEST(last_seen_at, $2), verified_at = GREATEST(verified_at, $3)
		WHERE id = $1 AND revoked_at IS NULL AND expires_at > $2`, sessionID, lastSeen, verified)
	if err != nil {
		return false, fmt.Errorf("postgres: touch session: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// RevokeSession implements application.AuthStore.
func (s AuthStore) RevokeSession(ctx context.Context, sessionID string, now time.Time) error {
	_, err := Conn(ctx, s.Pool).Exec(ctx,
		`UPDATE platform_session SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, sessionID, now)
	if err != nil {
		return fmt.Errorf("postgres: revoke session: %w", err)
	}
	return nil
}

// RevokeUserSessions implements application.AuthStore.
func (s AuthStore) RevokeUserSessions(ctx context.Context, userID string, now time.Time) error {
	_, err := Conn(ctx, s.Pool).Exec(ctx,
		`UPDATE platform_session SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, now)
	if err != nil {
		return fmt.Errorf("postgres: revoke user sessions: %w", err)
	}
	return nil
}
