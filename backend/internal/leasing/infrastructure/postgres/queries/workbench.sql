-- name: ListWorkbenchRows :many
-- Non-overlapping periods make start_date unique within each room.
WITH leases AS (
    SELECT l.room_id, l.id, l.tenant_id, l.start_date, l.end_date,
           row_number() OVER (PARTITION BY l.room_id ORDER BY l.start_date) AS seq,
           lead(l.start_date) OVER (PARTITION BY l.room_id ORDER BY l.start_date) IS NOT NULL AS has_next
    FROM leasing_lease l
)
SELECT r.id, r.property_id, coalesce(p.short_name, p.name)::text AS property_display_name,
       r.number, r.status, coalesce(leases.id::text, '')::text AS lease_id,
       coalesce(t.name, '')::text AS tenant_name, leases.start_date, leases.end_date,
       coalesce(leases.has_next, false)::boolean AS has_next, count(*) OVER () AS total
FROM leasing_room r
CROSS JOIN (SELECT @today::date AS today) d
JOIN leasing_property p ON p.id = r.property_id
LEFT JOIN leases ON leases.room_id = r.id
LEFT JOIN leasing_party t ON t.id = leases.tenant_id
WHERE (@property_id::text = '' OR r.property_id = nullif(@property_id::text, '')::uuid)
  AND (@room_id::text = '' OR r.id = nullif(@room_id::text, '')::uuid)
  AND (@room_id::text <> '' OR @query::text <> '' OR leases.seq = 1 OR leases.id IS NULL)
  AND (@query::text = ''
       OR strpos(lower(r.number), lower(@query::text)) > 0
       OR strpos(lower(t.name), lower((@query::text) COLLATE leasing_party_stroke)) > 0
       OR (@phone::text <> '' AND EXISTS (
           SELECT 1 FROM leasing_party_phone ph
           WHERE ph.party_id = t.id
             AND strpos(translate(ph.number, '-# ', ''), @phone::text) > 0
       )))
  AND (@mode::text = 'all'
       OR (@mode::text = 'expiring' AND leases.end_date <= d.today + 60)
       OR (@mode::text = 'vacant' AND leases.id IS NULL AND r.status = 'rentable' AND p.status = 'managed'))
ORDER BY CASE WHEN @mode::text = 'expiring' THEN leases.end_date < d.today - 90 END,
         CASE WHEN @mode::text = 'expiring' THEN leases.end_date END,
         coalesce(p.short_name, p.name) COLLATE leasing_party_stroke, p.id,
         r.number COLLATE leasing_room_number, r.id, leases.start_date
LIMIT @page_size::bigint OFFSET @row_offset::bigint;
