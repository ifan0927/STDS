-- name: ListParties :many
SELECT p.id, p.category, p.name,
       ARRAY(SELECT ph.number FROM leasing_party_phone ph
             WHERE ph.party_id = p.id ORDER BY ph.position)::text[] AS phones
FROM leasing_party p
WHERE (@category::text = '' OR p.category = @category)
  AND (strpos(lower(p.name), lower((@query::text) COLLATE leasing_party_stroke)) > 0
       OR EXISTS (
           SELECT 1 FROM leasing_party_phone ph
           WHERE ph.party_id = p.id
             AND strpos(replace(ph.number, '-', ''), nullif(replace(@query, '-', ''), '')) > 0
       ))
ORDER BY
    CASE WHEN @ordering::text = '-name' THEN p.name END DESC,
    p.name, p.id
LIMIT @page_size::bigint OFFSET @row_offset::bigint;

-- name: CountParties :one
SELECT count(*)
FROM leasing_party p
WHERE (@category::text = '' OR p.category = @category)
  AND (strpos(lower(p.name), lower((@query::text) COLLATE leasing_party_stroke)) > 0
       OR EXISTS (
           SELECT 1 FROM leasing_party_phone ph
           WHERE ph.party_id = p.id
             AND strpos(replace(ph.number, '-', ''), nullif(replace(@query, '-', ''), '')) > 0
       ));

-- name: CreateParty :one
INSERT INTO leasing_party (category, name)
VALUES (@category, @name)
RETURNING id;

-- name: CreatePartyPhone :exec
INSERT INTO leasing_party_phone (party_id, position, number)
VALUES (@party_id, @position, @number);
