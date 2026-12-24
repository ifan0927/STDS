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

-- name: CreateProperty :one
INSERT INTO leasing_property (name, address, landlord_id)
VALUES (@name, @address, @landlord_id)
RETURNING id;
