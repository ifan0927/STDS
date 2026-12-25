-- name: ListRooms :many
-- An empty property_id lists the rooms of every property; an empty query
-- matches every number. The area is 0 when not filled in; the table allows
-- only positive areas.
SELECT r.id, r.property_id, coalesce(p.short_name, p.name)::text AS property_display_name,
       r.number, r.type, coalesce(r.floor, '')::text AS floor,
       coalesce(r.area_hundredths, 0)::integer AS area_hundredths, r.status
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
