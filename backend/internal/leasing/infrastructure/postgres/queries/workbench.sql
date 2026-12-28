-- name: ListWorkbenchRows :many
-- Non-overlapping periods make start_date unique within each room.
WITH first_lease AS (
    SELECT DISTINCT ON (l.room_id) l.room_id, l.id, l.tenant_id, l.start_date, l.end_date,
           lead(l.start_date) OVER (PARTITION BY l.room_id ORDER BY l.start_date) IS NOT NULL AS has_next
    FROM leasing_lease l
    ORDER BY l.room_id, l.start_date
)
SELECT r.id, r.property_id, coalesce(p.short_name, p.name)::text AS property_display_name,
       r.number, r.status, coalesce(first_lease.id::text, '')::text AS lease_id,
       coalesce(t.name, '')::text AS tenant_name, first_lease.start_date, first_lease.end_date,
       coalesce(first_lease.has_next, false)::boolean AS has_next, count(*) OVER () AS total
FROM leasing_room r
CROSS JOIN (SELECT @today::date AS today) d
JOIN leasing_property p ON p.id = r.property_id
LEFT JOIN first_lease ON first_lease.room_id = r.id
LEFT JOIN leasing_party t ON t.id = first_lease.tenant_id
WHERE (@property_id::text = '' OR r.property_id = nullif(@property_id::text, '')::uuid)
  AND (@mode::text = 'all'
       OR (@mode::text = 'expiring' AND first_lease.end_date <= d.today + 60)
       OR (@mode::text = 'vacant' AND first_lease.id IS NULL AND r.status = 'rentable' AND p.status = 'managed'))
ORDER BY CASE WHEN @mode::text = 'expiring' THEN first_lease.end_date < d.today - 90 END,
         CASE WHEN @mode::text = 'expiring' THEN first_lease.end_date END,
         coalesce(p.short_name, p.name) COLLATE leasing_party_stroke, p.id,
         r.number COLLATE leasing_room_number, r.id, first_lease.start_date
LIMIT @page_size::bigint OFFSET @row_offset::bigint;
