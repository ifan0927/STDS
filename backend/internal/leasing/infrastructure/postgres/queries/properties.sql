-- name: ListProperties :many
SELECT p.id, coalesce(p.short_name, p.name)::text AS display_name, p.address,
       p.landlord_id, landlord.name AS landlord_name, p.status
FROM leasing_property p
JOIN leasing_party landlord ON landlord.id = p.landlord_id
WHERE (@status::text = '' OR p.status = @status)
ORDER BY
    CASE WHEN @ordering::text = '-name' THEN coalesce(p.short_name, p.name) END COLLATE leasing_party_stroke DESC,
    coalesce(p.short_name, p.name) COLLATE leasing_party_stroke, p.id
LIMIT @page_size::bigint OFFSET @row_offset::bigint;

-- name: CountProperties :one
SELECT count(*) FROM leasing_property p
WHERE (@status::text = '' OR p.status = @status);

-- name: LockPropertyNames :exec
-- See the advisory lock key list in platform's users.sql.
SELECT pg_advisory_xact_lock(2, 1);

-- name: PropertyNameConflicts :one
-- Read in a separate statement after acquiring the lock for a fresh snapshot.
SELECT EXISTS (
    SELECT 1 FROM leasing_property
    WHERE lower(name) = lower(@name::text) OR lower(short_name) = lower(@name)
) AS name_taken, EXISTS (
    SELECT 1 FROM leasing_property
    WHERE lower(name) = lower(@short_name::text) OR lower(short_name) = lower(@short_name)
) AS short_name_taken;

-- name: CreateProperty :one
INSERT INTO leasing_property (name, short_name, address, landlord_id, contact_id, facility_notes, notes)
VALUES (@name, nullif(@short_name::text, ''), @address, @landlord_id, nullif(@contact_id::text, '')::uuid,
        nullif(@facility_note::text, ''), nullif(@note::text, ''))
RETURNING id;
