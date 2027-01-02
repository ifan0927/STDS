-- name: ListRooms :many
-- An empty property_id lists the rooms of every property; an empty query
-- matches every number. The area is 0 when not filled in; the table allows
-- only positive areas.
SELECT r.id, r.property_id, coalesce(p.short_name, p.name)::text AS property_display_name,
       r.number, r.type, coalesce(r.floor, '')::text AS floor,
       coalesce(r.area_hundredths, 0)::integer AS area_hundredths, r.status,
       EXISTS (SELECT 1 FROM leasing_lease WHERE room_id = r.id AND voided_at IS NULL) AS has_leases,
       EXISTS (SELECT 1 FROM leasing_lease WHERE room_id = r.id AND voided_at IS NOT NULL) AS has_voided_leases
FROM leasing_room r
JOIN leasing_property p ON p.id = r.property_id
WHERE (@property_id::text = '' OR r.property_id = nullif(@property_id::text, '')::uuid)
  AND strpos(lower(r.number), lower(@query::text)) > 0
ORDER BY coalesce(p.short_name, p.name) COLLATE leasing_party_stroke, p.id,
         r.number COLLATE leasing_room_number, r.id
LIMIT @page_size::bigint OFFSET @row_offset::bigint;

-- name: CountRooms :one
SELECT count(*) FROM leasing_room r
WHERE (@property_id::text = '' OR r.property_id = nullif(@property_id::text, '')::uuid)
  AND strpos(lower(r.number), lower(@query::text)) > 0;

-- name: RoomByID :one
-- Rents in the order annual, semiannual, quarterly, monthly; facilities by
-- name as on a property, inactive ones included.
SELECT r.id, r.property_id, coalesce(p.short_name, p.name)::text AS property_display_name,
       r.number, r.type, coalesce(r.floor, '')::text AS floor,
       coalesce(r.area_hundredths, 0)::integer AS area_hundredths, r.status,
       r.has_meter, coalesce(r.notes, '')::text AS note,
       EXISTS (SELECT 1 FROM leasing_lease WHERE room_id = r.id AND voided_at IS NULL) AS has_leases,
       coalesce((
           SELECT jsonb_agg(jsonb_build_object(
               'tenantName', t.name, 'startDate', l.start_date, 'endDate', l.end_date,
               'voidedByName', u.display_name, 'voidedAt', l.voided_at, 'reason', l.void_reason)
               ORDER BY l.voided_at DESC, l.id)
           FROM leasing_lease l
           JOIN leasing_party t ON t.id = l.tenant_id
           JOIN platform_user u ON u.id = l.voided_by
           WHERE l.room_id = r.id AND l.voided_at IS NOT NULL
       ), '[]'::jsonb)::jsonb AS voided_leases,
       coalesce((
           SELECT jsonb_agg(jsonb_build_object('cycle', rr.cycle, 'monthlyRent', rr.monthly_rent,
                                               'billingHalfMonths', rr.billing_half_months)
                            ORDER BY array_position(ARRAY['annual', 'semiannual', 'quarterly', 'monthly'], rr.cycle))
           FROM leasing_room_rent rr
           WHERE rr.room_id = r.id
       ), '[]'::jsonb)::jsonb AS rents,
       coalesce((
           SELECT jsonb_agg(jsonb_build_object('id', f.id, 'name', f.name, 'category', f.category, 'status', f.status)
                            ORDER BY f.name, f.id)
           FROM leasing_room_facility rf
           JOIN leasing_facility f ON f.id = rf.facility_id
           WHERE rf.room_id = r.id
       ), '[]'::jsonb)::jsonb AS facilities
FROM leasing_room r
JOIN leasing_property p ON p.id = r.property_id
WHERE r.id = @id;

-- name: RoomRentsByID :many
-- Keep a room without any prices distinct from a missing room.
SELECT rr.cycle, rr.monthly_rent, rr.billing_half_months
FROM leasing_room r
LEFT JOIN leasing_room_rent rr ON rr.room_id = r.id
WHERE r.id = @id;

-- name: RoomNumberTaken :one
-- Run after locking the property, including inactive rooms in the check.
SELECT EXISTS (
    SELECT 1 FROM leasing_room
    WHERE property_id = @property_id AND lower(number) = lower(@number::text)
      AND id IS DISTINCT FROM nullif(@exclude_id::text, '')::uuid
) AS taken;

-- name: CreateRoom :one
INSERT INTO leasing_room (property_id, number, type, has_meter, floor, area_hundredths, notes)
VALUES (@property_id, @number, @type, @has_meter, nullif(@floor::text, ''),
        nullif(@area_hundredths::bigint, 0), nullif(@note::text, ''))
RETURNING id;

-- name: CreateRoomRent :exec
INSERT INTO leasing_room_rent (room_id, cycle, monthly_rent, billing_half_months)
VALUES (@room_id, @cycle, @monthly_rent::bigint, @billing_half_months::bigint);

-- name: RoomPropertyID :one
SELECT property_id FROM leasing_room WHERE id = @id;

-- name: LockRoom :one
SELECT id FROM leasing_room WHERE id = @id FOR UPDATE;

-- name: UpdateRoom :exec
UPDATE leasing_room
SET number = @number, type = @type, has_meter = @has_meter, floor = nullif(@floor::text, ''),
    area_hundredths = nullif(@area_hundredths::bigint, 0), notes = nullif(@note::text, '')
WHERE id = @id;

-- name: UpdateRoomStatus :exec
UPDATE leasing_room
SET status = @status
WHERE id = @id;

-- name: DeleteRoom :execrows
-- DELETE locks the room and cascades to its rents and facility selections.
DELETE FROM leasing_room WHERE id = @id;

-- name: ReplaceRoomRents :exec
-- Retained cycles keep both source columns. Leave unchanged rows untouched.
WITH removed AS (
    DELETE FROM leasing_room_rent
    WHERE room_id = @room_id AND NOT (cycle = ANY(@cycles::text[]))
)
INSERT INTO leasing_room_rent AS rent (room_id, cycle, monthly_rent, billing_half_months)
SELECT @room_id, unnest(@cycles::text[]), unnest(@amounts::bigint[]), unnest(@halves::bigint[])
ON CONFLICT (room_id, cycle) DO UPDATE
SET monthly_rent = excluded.monthly_rent, billing_half_months = excluded.billing_half_months
WHERE (rent.monthly_rent, rent.billing_half_months) IS DISTINCT FROM
      (excluded.monthly_rent, excluded.billing_half_months);

-- name: ReplaceRoomFacilities :exec
-- Preserve both source columns on retained links.
WITH removed AS (
    DELETE FROM leasing_room_facility
    WHERE room_id = @room_id AND NOT (facility_id = ANY(@ids::uuid[]))
)
INSERT INTO leasing_room_facility (room_id, facility_id)
SELECT @room_id, unnest(@ids::uuid[])
ON CONFLICT (room_id, facility_id) DO NOTHING;
