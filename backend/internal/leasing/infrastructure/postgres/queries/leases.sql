-- name: LeasePeriodOverlaps :one
-- Run separately after the room lock so the snapshot includes any previous writer.
SELECT EXISTS (
    SELECT 1 FROM leasing_lease
    WHERE room_id = @room_id
      AND daterange(start_date, end_date, '[]') && daterange(@start_date::date, @end_date::date, '[]')
);

-- name: InsertLease :one
INSERT INTO leasing_lease (room_id, tenant_id, start_date, end_date, cycle, monthly_rent, billing_half_months)
VALUES (@room_id, @tenant_id, @start_date, @end_date, @cycle, @monthly_rent::bigint, @billing_half_months::bigint)
RETURNING id;

-- name: InsertRentCharges :exec
INSERT INTO leasing_charge (lease_id, kind, period_start_date, period_end_date, due_date, amount)
SELECT @lease_id::uuid, 'rent', unnest(@starts::date[]), unnest(@ends::date[]),
       unnest(@due_dates::date[]), unnest(@amounts::bigint[]);

-- name: InsertDepositCharge :exec
INSERT INTO leasing_charge (lease_id, kind, due_date, amount)
VALUES (@lease_id, 'deposit', @due_date, @amount);

-- name: InsertDepositReceipt :one
WITH receipt AS (
    INSERT INTO leasing_receipt (charge_id, amount, received_date, method, handled_by, recorded_at)
    SELECT c.id, c.amount, @received_date::date, @method::text, @handled_by::uuid, @recorded_at::timestamptz
    FROM leasing_charge c
    WHERE c.lease_id = @lease_id AND c.kind = 'deposit'
    RETURNING id, handled_by
)
SELECT r.id, u.display_name AS handler_name
FROM receipt r JOIN platform_user u ON u.id = r.handled_by;
