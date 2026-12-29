-- name: ListParties :many
SELECT p.id, p.category, p.name, p.identity_type, p.identity_ciphertext,
       p.birth_date, p.registered_address, p.occupation, p.emergency_contact,
       EXISTS (SELECT 1 FROM leasing_property
               WHERE landlord_id = p.id OR contact_id = p.id) AS in_use,
       EXISTS (SELECT 1 FROM leasing_lease WHERE tenant_id = p.id) AS has_leases,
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
INSERT INTO leasing_party (category, name, identity_type, identity_ciphertext, identity_lookup,
                           birth_date, registered_address, occupation, emergency_contact)
VALUES (@category, @name, sqlc.narg(identity_type), sqlc.narg(identity_ciphertext), sqlc.narg(identity_lookup),
        sqlc.narg(birth_date), sqlc.narg(registered_address), sqlc.narg(occupation), sqlc.narg(emergency_contact))
RETURNING id;

-- name: CreatePartyPhone :exec
INSERT INTO leasing_party_phone (party_id, position, number)
VALUES (@party_id, @position, @number);

-- name: LockParty :one
SELECT id FROM leasing_party WHERE id = @id FOR UPDATE;

-- name: LockPropertyParties :many
SELECT id FROM leasing_party
WHERE id = ANY(@ids::uuid[])
ORDER BY id FOR UPDATE;

-- name: PartyByID :one
SELECT p.id, p.category, p.name, p.identity_type, p.identity_ciphertext, p.identity_lookup,
       p.birth_date, p.registered_address, p.occupation, p.emergency_contact,
       EXISTS (SELECT 1 FROM leasing_property
               WHERE landlord_id = p.id OR contact_id = p.id) AS in_use,
       EXISTS (SELECT 1 FROM leasing_lease WHERE tenant_id = p.id) AS has_leases,
       ARRAY(SELECT ph.number FROM leasing_party_phone ph
             WHERE ph.party_id = p.id ORDER BY ph.position)::text[] AS phones
FROM leasing_party p
WHERE p.id = @id;

-- name: PartyByIdentity :one
SELECT p.id, p.category, p.name, p.identity_type, p.identity_ciphertext, p.identity_lookup,
       p.birth_date, p.registered_address, p.occupation, p.emergency_contact,
       EXISTS (SELECT 1 FROM leasing_property
               WHERE landlord_id = p.id OR contact_id = p.id) AS in_use,
       EXISTS (SELECT 1 FROM leasing_lease WHERE tenant_id = p.id) AS has_leases,
       ARRAY(SELECT ph.number FROM leasing_party_phone ph
             WHERE ph.party_id = p.id ORDER BY ph.position)::text[] AS phones
FROM leasing_party p
WHERE p.identity_lookup = @identity_lookup;

-- name: UpdateParty :exec
UPDATE leasing_party
SET category = @category, name = @name,
    identity_type = sqlc.narg(identity_type),
    identity_ciphertext = sqlc.narg(identity_ciphertext),
    identity_lookup = sqlc.narg(identity_lookup),
    birth_date = sqlc.narg(birth_date),
    registered_address = sqlc.narg(registered_address),
    occupation = sqlc.narg(occupation),
    emergency_contact = sqlc.narg(emergency_contact)
WHERE id = @id;

-- name: DeletePartyPhones :exec
DELETE FROM leasing_party_phone WHERE party_id = @party_id;

-- name: DeleteParty :execrows
DELETE FROM leasing_party WHERE id = @id;
