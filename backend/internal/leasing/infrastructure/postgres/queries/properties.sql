-- name: ListProperties :many
SELECT p.id, coalesce(p.short_name, p.name)::text AS display_name, p.address,
       p.landlord_id, landlord.name AS landlord_name, p.status,
       EXISTS (SELECT 1 FROM leasing_room WHERE property_id = p.id) AS has_rooms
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

-- name: LockProperty :one
SELECT id FROM leasing_property WHERE id = @id FOR UPDATE;

-- name: PropertyStatusByID :one
-- Room creation checks management status before reading any rooms.
SELECT status FROM leasing_property WHERE id = @id;

-- name: PropertyByID :one
SELECT p.id, p.name, coalesce(p.short_name, '')::text AS short_name, p.address, p.status,
       EXISTS (SELECT 1 FROM leasing_room WHERE property_id = p.id) AS has_rooms,
       coalesce(p.facility_notes, '')::text AS facility_note, coalesce(p.notes, '')::text AS note,
       coalesce((
           SELECT jsonb_agg(jsonb_build_object('id', f.id, 'name', f.name, 'category', f.category, 'status', f.status)
                            ORDER BY f.name, f.id)
           FROM leasing_property_facility pf
           JOIN leasing_facility f ON f.id = pf.facility_id
           WHERE pf.property_id = p.id
       ), '[]'::jsonb)::jsonb AS facilities,
       landlord.id AS landlord_id, landlord.name AS landlord_name, landlord.category AS landlord_category,
       ARRAY(SELECT ph.number FROM leasing_party_phone ph
             WHERE ph.party_id = landlord.id ORDER BY ph.position)::text[] AS landlord_phones,
       coalesce(contact.id::text, '')::text AS contact_id,
       coalesce(contact.name, '')::text AS contact_name, coalesce(contact.category, '')::text AS contact_category,
       ARRAY(SELECT ph.number FROM leasing_party_phone ph
             WHERE ph.party_id = contact.id ORDER BY ph.position)::text[] AS contact_phones
FROM leasing_property p
JOIN leasing_party landlord ON landlord.id = p.landlord_id
LEFT JOIN leasing_party contact ON contact.id = p.contact_id
WHERE p.id = @id;

-- name: LockPropertyNames :exec
-- See the advisory lock key list in platform's users.sql.
SELECT pg_advisory_xact_lock(2, 1);

-- name: PropertyNameConflicts :one
-- Read in a separate statement after acquiring the lock for a fresh snapshot.
SELECT EXISTS (
    SELECT 1 FROM leasing_property
    WHERE id IS DISTINCT FROM nullif(@exclude_id::text, '')::uuid
      AND (lower(name) = lower(@name::text) OR lower(short_name) = lower(@name))
) AS name_taken, EXISTS (
    SELECT 1 FROM leasing_property
    WHERE id IS DISTINCT FROM nullif(@exclude_id::text, '')::uuid
      AND (lower(name) = lower(@short_name::text) OR lower(short_name) = lower(@short_name))
) AS short_name_taken;

-- name: CreateProperty :one
INSERT INTO leasing_property (name, short_name, address, landlord_id, contact_id, facility_notes, notes)
VALUES (@name, nullif(@short_name::text, ''), @address, @landlord_id, nullif(@contact_id::text, '')::uuid,
        nullif(@facility_note::text, ''), nullif(@note::text, ''))
RETURNING id;

-- name: UpdateProperty :exec
UPDATE leasing_property
SET name = @name, short_name = nullif(@short_name::text, ''), address = @address,
    landlord_id = @landlord_id, contact_id = nullif(@contact_id::text, '')::uuid,
    facility_notes = nullif(@facility_note::text, ''), notes = nullif(@note::text, '')
WHERE id = @id;

-- name: UpdatePropertyStatus :exec
UPDATE leasing_property
SET status = @status
WHERE id = @id;

-- name: LockPropertyFacilities :many
SELECT id FROM leasing_facility
WHERE id = ANY(@ids::uuid[])
ORDER BY id FOR UPDATE;

-- name: PropertyFacilitiesByIDs :many
SELECT id, name, category, status FROM leasing_facility
WHERE id = ANY(@ids::uuid[])
ORDER BY name, id;

-- name: ReplacePropertyFacilities :exec
-- Preserve the source columns on retained links.
WITH removed AS (
    DELETE FROM leasing_property_facility
    WHERE property_id = @property_id AND NOT (facility_id = ANY(@ids::uuid[]))
)
INSERT INTO leasing_property_facility (property_id, facility_id)
SELECT @property_id, unnest(@ids::uuid[])
ON CONFLICT (property_id, facility_id) DO NOTHING;

-- name: DeleteProperty :execrows
DELETE FROM leasing_property WHERE id = @id;
