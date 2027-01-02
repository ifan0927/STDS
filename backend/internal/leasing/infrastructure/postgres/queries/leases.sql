-- name: LeasePeriodOverlaps :one
-- Run separately after the room lock so the snapshot includes any previous writer.
SELECT EXISTS (
    SELECT 1 FROM leasing_lease
    WHERE room_id = @room_id AND voided_at IS NULL
      AND daterange(start_date, end_date, '[]') && daterange(@start_date::date, @end_date::date, '[]')
);

-- name: InsertLease :one
INSERT INTO leasing_lease (room_id, tenant_id, start_date, end_date, cycle, monthly_rent, billing_half_months)
VALUES (@room_id, @tenant_id, @start_date, @end_date, @cycle, @monthly_rent::bigint, @billing_half_months::bigint)
RETURNING id;

-- name: InsertRentCharges :execrows
INSERT INTO leasing_charge (lease_id, kind, period_start_date, period_end_date, due_date, amount,
                            cycle, monthly_rent, billing_half_months, full_period_start_date)
SELECT l.id, 'rent', unnest(@starts::date[]), unnest(@ends::date[]),
       unnest(@due_dates::date[]), unnest(@amounts::bigint[]),
       unnest(@cycles::text[]), unnest(@monthly_rents::bigint[]), unnest(@billing_half_months::bigint[]),
       unnest(@full_starts::date[])
FROM leasing_lease l
WHERE l.id = @lease_id::uuid;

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

-- name: LeaseDetails :many
SELECT l.id, l.room_id, l.tenant_id, l.start_date, l.end_date, l.cycle, l.monthly_rent, l.billing_half_months,
       (l.voided_at IS NOT NULL)::boolean AS lease_voided, (p.status = 'ended')::boolean AS property_ended,
       r.number, r.property_id, coalesce(p.short_name, p.name)::text AS property_display_name,
       t.name AS tenant_name, t.category, t.identity_type, t.identity_ciphertext,
       ARRAY(SELECT ph.number FROM leasing_party_phone ph
             WHERE ph.party_id = t.id ORDER BY ph.position)::text[] AS phones,
       coalesce(c.full_period_start_date < c.period_start_date, false)::boolean AS supplement,
       c.kind, c.cycle AS charge_cycle, c.monthly_rent AS charge_monthly_rent,
       c.billing_half_months AS charge_half_months,
       c.period_start_date, c.period_end_date, c.due_date, c.id AS charge_id, c.amount AS original_amount,
       (b.charge_id IS NOT NULL)::boolean AS has_balance, coalesce(b.amount_due, 0)::bigint AS amount,
       coalesce(b.amount_received, 0)::bigint AS paid, coalesce(b.amount_outstanding, 0)::bigint AS outstanding,
       coalesce(b.is_settled, false)::boolean AS settled,
       a.adjusted_at, coalesce(ad.display_name, '')::text AS adjusted_by_name,
       d.recorded_at, coalesce(d.is_settlement, false)::boolean AS is_settlement,
       v.voided_at, coalesce(v.reason, '')::text AS reason, coalesce(vu.display_name, '')::text AS voided_by_name,
       coalesce(d.id::text, '')::text AS receipt_id, coalesce(d.amount, 0)::bigint AS received_amount,
       d.received_date, coalesce(d.method, '')::text AS method, coalesce(u.display_name, '')::text AS handler_name
FROM leasing_lease l
JOIN leasing_room r ON r.id = l.room_id
JOIN leasing_property p ON p.id = r.property_id
JOIN leasing_party t ON t.id = l.tenant_id
JOIN leasing_charge c ON c.lease_id = l.id
LEFT JOIN leasing_charge_balance b ON b.charge_id = c.id
LEFT JOIN LATERAL (
    SELECT adjusted_by, adjusted_at FROM leasing_charge_adjustment
    WHERE charge_id = c.id ORDER BY id DESC LIMIT 1
) a ON true
LEFT JOIN platform_user ad ON ad.id = a.adjusted_by
LEFT JOIN leasing_receipt d ON d.charge_id = c.id
LEFT JOIN leasing_receipt_void v ON v.receipt_id = d.id
LEFT JOIN platform_user vu ON vu.id = v.voided_by
LEFT JOIN platform_user u ON u.id = d.handled_by
WHERE l.id = @id AND (b.charge_id IS NOT NULL OR d.id IS NOT NULL)
ORDER BY c.period_start_date NULLS LAST, c.id, d.received_date, d.id;

-- name: OtherLeases :many
SELECT l.id, t.name AS tenant_name, l.start_date, l.end_date
FROM leasing_lease l
JOIN leasing_party t ON t.id = l.tenant_id
WHERE l.room_id = @room_id AND l.id <> @id AND l.voided_at IS NULL
ORDER BY l.start_date;

-- name: LeaseParents :one
SELECT r.property_id, l.room_id
FROM leasing_lease l JOIN leasing_room r ON r.id = l.room_id
WHERE l.id = @id;

-- name: LockLease :one
SELECT (voided_at IS NOT NULL)::boolean AS voided FROM leasing_lease WHERE id = @id FOR UPDATE;

-- name: HasRentReceipts :one
-- Use a fresh snapshot after LockLease, including any rent collected while waiting.
SELECT EXISTS (
    SELECT 1 FROM leasing_charge c
    JOIN leasing_receipt r ON r.charge_id = c.id
    WHERE c.lease_id = @lease_id AND c.kind = 'rent'
      AND NOT EXISTS (SELECT 1 FROM leasing_receipt_void v WHERE v.receipt_id = r.id)
);

-- name: VoidLeaseAndDepositReceipts :one
WITH voided AS (
    UPDATE leasing_lease AS lease
    SET voided_by = @actor_id::uuid, voided_at = @void_time::timestamptz, void_reason = @reason::text
    WHERE lease.id = @lease_id AND lease.voided_at IS NULL
    RETURNING lease.id, lease.voided_by, lease.voided_at, lease.void_reason
), deposit_voids AS (
    INSERT INTO leasing_receipt_void (receipt_id, voided_by, voided_at, reason, canceled_settlement_id)
    SELECT r.id, l.voided_by, l.voided_at, l.void_reason,
           CASE WHEN r.is_settlement AND NOT EXISTS (
               SELECT 1 FROM leasing_receipt_void v WHERE v.canceled_settlement_id = r.id
           ) THEN r.id END
    FROM voided l
    JOIN leasing_charge c ON c.lease_id = l.id AND c.kind = 'deposit'
    JOIN leasing_receipt r ON r.charge_id = c.id
    WHERE NOT EXISTS (SELECT 1 FROM leasing_receipt_void v WHERE v.receipt_id = r.id)
)
SELECT u.display_name FROM voided l JOIN platform_user u ON u.id = l.voided_by;

-- name: OutstandingForReceipts :many
-- Use a fresh snapshot after LockLease has returned.
SELECT c.id, b.amount_outstanding::bigint AS outstanding
FROM leasing_charge c
JOIN leasing_charge_balance b ON b.charge_id = c.id
WHERE c.lease_id = @lease_id;

-- name: RecordedReceiptAmounts :many
SELECT DISTINCT r.amount
FROM leasing_receipt r
JOIN leasing_charge c ON c.id = r.charge_id
WHERE c.lease_id = @lease_id AND r.received_date = @received_date AND r.method = @method
  AND NOT EXISTS (SELECT 1 FROM leasing_receipt_void v WHERE v.receipt_id = r.id);

-- name: InsertReceipt :one
INSERT INTO leasing_receipt (charge_id, amount, received_date, method, handled_by, recorded_at, is_settlement)
VALUES (@charge_id, @amount, @received_date, @method, @handled_by, @recorded_at, @is_settlement)
RETURNING id;

-- name: ReceiptForVoid :one
-- Read after the lease lock so a waiting writer sees the previous commit.
SELECT r.id, r.charge_id, r.amount, r.method, r.received_date, r.is_settlement, u.display_name AS handler_name,
       EXISTS (SELECT 1 FROM leasing_receipt_void v WHERE v.receipt_id = r.id) AS voided
FROM leasing_receipt r
JOIN leasing_charge c ON c.id = r.charge_id
JOIN platform_user u ON u.id = r.handled_by
WHERE c.lease_id = @lease_id AND r.id = @receipt_id;

-- name: InsertReceiptVoid :one
WITH void AS (
    INSERT INTO leasing_receipt_void (receipt_id, voided_by, voided_at, reason, canceled_settlement_id)
    VALUES (@receipt_id, @voided_by, @voided_at, @reason, (
        SELECT s.id FROM leasing_receipt s
        WHERE s.charge_id = @charge_id AND s.is_settlement
          AND NOT EXISTS (SELECT 1 FROM leasing_receipt_void v
                          WHERE v.receipt_id = s.id OR v.canceled_settlement_id = s.id)
    ))
    RETURNING voided_by
)
SELECT u.display_name FROM void JOIN platform_user u ON u.id = void.voided_by;

-- name: ChargeForAdjustment :one
-- Run after LockLease so a concurrent receipt is visible after waiting.
SELECT c.amount AS original_amount, b.amount_due::bigint AS amount_due,
       (b.amount_received > 0)::boolean AS has_receipts
FROM leasing_charge c
JOIN leasing_charge_balance b ON b.charge_id = c.id
WHERE c.lease_id = @lease_id AND c.id = @charge_id;

-- name: InsertChargeAdjustment :one
WITH adjustment AS (
    INSERT INTO leasing_charge_adjustment (charge_id, previous_amount, new_amount, adjusted_by, adjusted_at)
    VALUES (@charge_id, @previous_amount, @new_amount, @adjusted_by, @adjusted_at)
    RETURNING adjusted_by
)
SELECT u.display_name FROM adjustment JOIN platform_user u ON u.id = adjustment.adjusted_by;

-- name: LeaseRentSchedule :many
-- One snapshot for the schedule, the next lease and all append-only event counts.
SELECT l.start_date, l.cycle, l.monthly_rent, l.billing_half_months,
       (l.voided_at IS NOT NULL)::boolean AS voided, (p.status = 'ended')::boolean AS property_ended,
       (SELECT min(n.start_date) FROM leasing_lease n
        WHERE n.room_id = l.room_id AND n.start_date > l.end_date AND n.voided_at IS NULL)::date AS next_start,
       (SELECT count(*) FROM leasing_lease_change ch WHERE ch.lease_id = @id)::bigint AS changes,
       coalesce(c.id::text, '')::text AS charge_id, c.period_start_date, c.period_end_date, c.due_date,
       coalesce(c.kind = 'rent' AND c.superseded_by_change_id IS NULL, false)::boolean AS active_rent,
       coalesce(c.full_period_start_date < c.period_start_date, false)::boolean AS supplement,
       c.cycle AS charge_cycle, c.billing_half_months AS charge_half_months, c.full_period_start_date,
       c.monthly_rent AS charge_rent, c.amount AS original_amount, coalesce(a.new_amount, c.amount, 0)::bigint AS amount_due,
       coalesce(a.adjustments, 0)::bigint AS adjustments, payments.receipts, payments.voids
FROM leasing_lease l
JOIN leasing_room r ON r.id = l.room_id
JOIN leasing_property p ON p.id = r.property_id
LEFT JOIN leasing_charge c ON c.lease_id = l.id
LEFT JOIN LATERAL (
    SELECT new_amount, count(*) OVER () AS adjustments
    FROM leasing_charge_adjustment adj WHERE adj.charge_id = c.id ORDER BY adj.id DESC LIMIT 1
) a ON true
CROSS JOIN LATERAL (
    SELECT count(*) AS receipts, count(v.receipt_id) AS voids
    FROM leasing_receipt d LEFT JOIN leasing_receipt_void v ON v.receipt_id = d.id
    WHERE d.charge_id = c.id
) payments
WHERE l.id = @id
ORDER BY c.period_start_date, c.id;

-- name: InsertRentChange :one
INSERT INTO leasing_lease_change (lease_id, kind, effective_period_start_date, previous_end_date, new_end_date,
                                  previous_monthly_rent, new_monthly_rent, changed_by, changed_at)
SELECT l.id, 'rent', c.period_start_date, l.end_date, l.end_date,
       c.monthly_rent, @monthly_rent::bigint, @actor_id::uuid, @changed_at::timestamptz
FROM leasing_lease l JOIN leasing_charge c ON c.lease_id = l.id
WHERE l.id = @lease_id AND c.id = @from_charge_id AND c.superseded_by_change_id IS NULL
RETURNING id;

-- name: InsertRenewalChange :one
INSERT INTO leasing_lease_change (lease_id, kind, effective_period_start_date, previous_end_date, new_end_date,
                                  previous_monthly_rent, new_monthly_rent, changed_by, changed_at)
SELECT l.id, 'renewal', @effective_start::date, l.end_date, @end_date::date,
       l.monthly_rent, @monthly_rent::bigint, @actor_id::uuid, @changed_at::timestamptz
FROM leasing_lease l WHERE l.id = @lease_id
RETURNING id;

-- name: SupersedeRentCharges :execrows
UPDATE leasing_charge SET superseded_by_change_id = @change_id::uuid
WHERE lease_id = @lease_id AND id = ANY(@charge_ids::uuid[]) AND superseded_by_change_id IS NULL;

-- name: ApplyLeaseChange :execrows
UPDATE leasing_lease l SET monthly_rent = ch.new_monthly_rent, end_date = ch.new_end_date
FROM leasing_lease_change ch
WHERE ch.id = @change_id AND ch.lease_id = l.id AND l.id = @lease_id;

-- name: LeaseChanges :many
SELECT ch.kind, ch.changed_at, u.display_name, ch.previous_end_date, ch.new_end_date,
       ch.effective_period_start_date, ch.previous_monthly_rent, ch.new_monthly_rent
FROM leasing_lease_change ch
JOIN platform_user u ON u.id = ch.changed_by
WHERE ch.lease_id = @lease_id
ORDER BY ch.changed_at DESC, ch.id DESC;
