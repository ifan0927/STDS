-- name: UpdateUserBySubject :one
-- Syncs the email of the user linked to this Google account. The display
-- name is left as it is: administrators manage it.
UPDATE platform_user
SET email = @email, updated_at = @now
WHERE google_subject = @google_subject::text
RETURNING id;

-- name: InsertOrClaimUser :one
-- Creates the user with the Google account's name, or links a user with
-- this email that has no Google account yet, keeping the display name an
-- administrator gave. Returns no row when the email belongs to another
-- account.
INSERT INTO platform_user (email, google_subject, display_name, created_at, updated_at)
VALUES (@email, @google_subject::text, @display_name, @now, @now)
ON CONFLICT (email) DO UPDATE
    SET google_subject = EXCLUDED.google_subject,
        updated_at     = EXCLUDED.updated_at
    WHERE platform_user.google_subject IS NULL
RETURNING id;

-- name: UserWithRoles :one
SELECT u.id, u.email, u.display_name, u.is_active,
       coalesce(array_agg(r.role ORDER BY r.role) FILTER (WHERE r.role IS NOT NULL), '{}')::text[] AS roles
FROM platform_user u
LEFT JOIN platform_user_role r ON r.user_id = u.id
WHERE u.id = @id
GROUP BY u.id;

-- name: ClaimAdminBootstrap :execrows
-- The single-row table's primary key makes a concurrent claim wait for the
-- first one and then do nothing.
INSERT INTO platform_admin_bootstrap (user_id, completed_at)
VALUES (@user_id, @completed_at)
ON CONFLICT (singleton) DO NOTHING;

-- name: GrantRole :exec
INSERT INTO platform_user_role (user_id, role, granted_at)
VALUES (@user_id, @role, @granted_at)
ON CONFLICT (user_id, role) DO NOTHING;

-- name: SaveRefreshToken :exec
INSERT INTO platform_google_token (user_id, refresh_token_encrypted, updated_at)
VALUES (@user_id, @refresh_token_encrypted, @updated_at)
ON CONFLICT (user_id) DO UPDATE
    SET refresh_token_encrypted = EXCLUDED.refresh_token_encrypted,
        updated_at              = EXCLUDED.updated_at;

-- name: RefreshToken :one
SELECT refresh_token_encrypted FROM platform_google_token WHERE user_id = @user_id;

-- name: CreateSession :exec
INSERT INTO platform_session (token_hash, user_id, provider, created_at, expires_at, last_seen_at, verified_at)
VALUES (@token_hash, @user_id, @provider, @created_at, @expires_at, @last_seen_at, @verified_at);

-- name: SessionByTokenHash :one
SELECT id, user_id, provider, created_at, expires_at, last_seen_at, verified_at, revoked_at
FROM platform_session
WHERE token_hash = @token_hash;

-- name: TouchSession :execrows
-- Only a live session is touched, and its times never move backwards.
UPDATE platform_session
SET last_seen_at = GREATEST(last_seen_at, @last_seen::timestamptz),
    verified_at  = GREATEST(verified_at, @verified::timestamptz)
WHERE id = @id AND revoked_at IS NULL AND expires_at > @last_seen::timestamptz;

-- name: RevokeSession :exec
UPDATE platform_session SET revoked_at = @revoked_at::timestamptz
WHERE id = @id AND revoked_at IS NULL;

-- name: RevokeUserSessions :exec
UPDATE platform_session SET revoked_at = @revoked_at::timestamptz
WHERE user_id = @user_id AND revoked_at IS NULL;
