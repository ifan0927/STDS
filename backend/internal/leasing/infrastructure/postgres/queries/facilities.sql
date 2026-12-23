-- name: ListFacilities :many
SELECT id, category, name, status
FROM leasing_facility
WHERE (@category::text = '' OR category = @category)
  AND (@status::text = '' OR status = @status)
  AND strpos(lower(name), lower(@query::text)) > 0
ORDER BY
    CASE WHEN @ordering::text = 'default' THEN category = 'room' END DESC,
    CASE WHEN @ordering = '-name' THEN name END DESC,
    name, id
LIMIT @page_size::bigint OFFSET @row_offset::bigint;

-- name: CountFacilities :one
SELECT count(*)
FROM leasing_facility
WHERE (@category::text = '' OR category = @category)
  AND (@status::text = '' OR status = @status)
  AND strpos(lower(name), lower(@query::text)) > 0;

-- name: CreateFacility :one
INSERT INTO leasing_facility (category, name)
VALUES (@category, @name)
RETURNING id, category, name, status;

-- name: LockFacility :one
SELECT id FROM leasing_facility WHERE id = @id FOR UPDATE;

-- name: FacilityByID :one
SELECT id, category, name, status FROM leasing_facility WHERE id = @id;

-- name: UpdateFacilityName :exec
UPDATE leasing_facility
SET name = @name
WHERE id = @id;

-- name: UpdateFacilityStatus :exec
UPDATE leasing_facility
SET status = @status
WHERE id = @id;
