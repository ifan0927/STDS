-- name: TryLockIdempotencyKey :one
-- Transaction-level advisory lock on a hash of the actor and key. Hashes
-- use the single-bigint key form; fixed locks use the two-integer form
-- (users.sql: LockAdmins), so the two never collide.
SELECT pg_try_advisory_xact_lock(
    hashtextextended('platform_idempotency_key/' || @actor_id::text || '/' || @key::text, 0))::boolean AS locked;

-- name: FindIdempotencyKey :one
SELECT action, request_hash, result, refused
FROM platform_idempotency_key
WHERE actor_id = @actor_id AND key = @key;

-- name: SaveIdempotencyKey :exec
INSERT INTO platform_idempotency_key (actor_id, key, action, request_hash, result, refused, created_at)
VALUES (@actor_id, @key, @action, @request_hash, @result, @refused, @created_at);

-- name: DeleteIdempotencyKeysBefore :execrows
DELETE FROM platform_idempotency_key
WHERE created_at < @cutoff;
