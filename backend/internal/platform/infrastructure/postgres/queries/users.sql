-- People management. A person's status is derived as in
-- domain.DeriveUserStatus: inactive once deactivated, otherwise pending
-- until the first login links a Google account, otherwise active.

-- name: ListUsers :many
-- One page of the people matching the filter. @pattern is a LIKE pattern
-- whose % _ \ are already escaped, or '' for everyone; @status is a status
-- or '' for any. @sort_key is one of the columns below; people who tie are
-- ordered by id, so pages never overlap. Keep the WHERE clause equal to
-- CountUsers.
SELECT u.id, u.email, u.display_name, u.is_active, (u.google_subject IS NOT NULL)::boolean AS logged_in,
       u.created_at, u.updated_at,
       ARRAY(SELECT r.role FROM platform_user_role r WHERE r.user_id = u.id ORDER BY r.role)::text[] AS roles
FROM platform_user u
WHERE (@pattern::text = '' OR u.email ILIKE @pattern ESCAPE '\' OR u.display_name ILIKE @pattern ESCAPE '\')
  AND (@status::text = '' OR @status = CASE WHEN NOT u.is_active THEN 'inactive'
                                            WHEN u.google_subject IS NULL THEN 'pending'
                                            ELSE 'active' END)
ORDER BY
    CASE WHEN @sort_key::text = 'email'        AND NOT @descending::boolean THEN u.email        END ASC,
    CASE WHEN @sort_key       = 'email'        AND @descending              THEN u.email        END DESC,
    CASE WHEN @sort_key       = 'display_name' AND NOT @descending          THEN u.display_name END ASC,
    CASE WHEN @sort_key       = 'display_name' AND @descending              THEN u.display_name END DESC,
    CASE WHEN @sort_key       = 'created_at'   AND NOT @descending          THEN u.created_at   END ASC,
    CASE WHEN @sort_key       = 'created_at'   AND @descending              THEN u.created_at   END DESC,
    u.id
LIMIT @page_size::bigint OFFSET @row_offset::bigint;

-- name: CountUsers :one
-- The number of people ListUsers matches, on all pages.
SELECT count(*)
FROM platform_user u
WHERE (@pattern::text = '' OR u.email ILIKE @pattern ESCAPE '\' OR u.display_name ILIKE @pattern ESCAPE '\')
  AND (@status::text = '' OR @status = CASE WHEN NOT u.is_active THEN 'inactive'
                                            WHEN u.google_subject IS NULL THEN 'pending'
                                            ELSE 'active' END);

-- name: UserByID :one
SELECT u.id, u.email, u.display_name, u.is_active, (u.google_subject IS NOT NULL)::boolean AS logged_in,
       u.created_at, u.updated_at,
       ARRAY(SELECT r.role FROM platform_user_role r WHERE r.user_id = u.id ORDER BY r.role)::text[] AS roles
FROM platform_user u
WHERE u.id = @id;

-- name: LockUser :one
-- Locks the user's row until the transaction ends. It reads nothing else:
-- see UserStore.LockUserByID for why the person is read by a separate
-- statement.
SELECT id FROM platform_user WHERE id = @id FOR UPDATE;

-- name: CreateUser :one
-- A person an administrator adds before their first login.
INSERT INTO platform_user (email, display_name, created_at, updated_at)
VALUES (@email, @display_name, @now, @now)
RETURNING id;

-- name: UpdateUserDetails :exec
UPDATE platform_user
SET email = @email, display_name = @display_name, updated_at = @now
WHERE id = @id;

-- name: DeactivateUser :exec
UPDATE platform_user
SET is_active = false, updated_at = @now
WHERE id = @id;

-- name: RemoveRolesExcept :exec
-- Removes the user's roles that are not in @roles.
DELETE FROM platform_user_role
WHERE user_id = @user_id AND role <> ALL (@roles::text[]);

-- name: GrantRoles :exec
-- Grants every role in @roles the user does not hold yet; roles already
-- held keep their grant time.
INSERT INTO platform_user_role (user_id, role, granted_at)
SELECT @user_id::uuid, unnest(@roles::text[]), @granted_at::timestamptz
ON CONFLICT (user_id, role) DO NOTHING;

-- name: LockAdmins :exec
-- The administrators lock: a transaction-level advisory lock on a fixed
-- key; see UserStore.LockAdmins. The application's advisory lock keys:
--   (1, 1)            the administrators lock (this query)
--   (2, 1)            property names and short names (leasing properties.sql)
--   one bigint hash   an idempotency key (idempotency.sql)
-- Fixed locks use the two-integer form, the first integer naming the
-- module (1 = platform, 2 = leasing). PostgreSQL keeps two-integer and single-bigint
-- keys apart, so no hash can ever take a fixed lock.
SELECT pg_advisory_xact_lock(1, 1);

-- name: CountActiveAdmins :one
-- Active administrators as in domain.IsActiveAdmin: not deactivated,
-- logged in, and holding @role, the admin role.
SELECT count(*)
FROM platform_user u
JOIN platform_user_role r ON r.user_id = u.id AND r.role = @role
WHERE u.is_active AND u.google_subject IS NOT NULL;
