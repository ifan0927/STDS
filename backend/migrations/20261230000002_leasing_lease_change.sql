-- +goose Up
CREATE TABLE leasing_lease_change (
    id                          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lease_id                    uuid NOT NULL REFERENCES leasing_lease(id),
    kind                        text NOT NULL CHECK (kind IN ('rent', 'renewal')),
    effective_period_start_date date NOT NULL,
    previous_end_date           date NOT NULL,
    new_end_date                date NOT NULL,
    previous_monthly_rent       integer NOT NULL CHECK (previous_monthly_rent > 0),
    new_monthly_rent            integer NOT NULL CHECK (new_monthly_rent > 0),
    changed_by                  uuid NOT NULL REFERENCES platform_user(id),
    changed_at                  timestamptz NOT NULL,
    source_system               text,
    legacy_id                   text,
    -- A charge can only be superseded by a change on its own lease.
    UNIQUE (lease_id, id)
);

CREATE INDEX leasing_lease_change_changed_by_idx ON leasing_lease_change (changed_by);

COMMENT ON TABLE leasing_lease_change IS '租約的租金調整與續約紀錄，只能新增';
COMMENT ON COLUMN leasing_lease_change.id IS '租約異動識別碼';
COMMENT ON COLUMN leasing_lease_change.lease_id IS '異動的租約識別碼';
COMMENT ON COLUMN leasing_lease_change.kind IS '異動種類，rent 為調整租金，renewal 為續約';
COMMENT ON COLUMN leasing_lease_change.effective_period_start_date IS '異動生效的期別起日';
COMMENT ON COLUMN leasing_lease_change.previous_end_date IS '異動前的租約到期日';
COMMENT ON COLUMN leasing_lease_change.new_end_date IS '異動後的租約到期日';
COMMENT ON COLUMN leasing_lease_change.previous_monthly_rent IS '異動前的月租金，整數元';
COMMENT ON COLUMN leasing_lease_change.new_monthly_rent IS '異動後的月租金，整數元';
COMMENT ON COLUMN leasing_lease_change.changed_by IS '異動人的使用者識別碼';
COMMENT ON COLUMN leasing_lease_change.changed_at IS '異動時間（UTC）';
COMMENT ON COLUMN leasing_lease_change.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_lease_change.legacy_id IS '租約異動在舊系統的編號';

CREATE TRIGGER leasing_lease_change_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON leasing_lease_change
    FOR EACH STATEMENT EXECUTE FUNCTION leasing_reject_payment_change();

COMMENT ON FUNCTION leasing_reject_payment_change() IS '觸發函式，拒絕更新、刪除或清空收款紀錄、收款作廢紀錄、應繳金額調整紀錄與租約異動紀錄';

-- Replace the blanket update ban in the same transaction as the backfill.
DROP TRIGGER leasing_charge_no_update ON leasing_charge;

ALTER TABLE leasing_charge
    ADD COLUMN cycle text CHECK (cycle IN ('annual', 'semiannual', 'quarterly', 'monthly')),
    ADD COLUMN monthly_rent integer CHECK (monthly_rent > 0),
    ADD COLUMN billing_half_months integer,
    ADD COLUMN full_period_start_date date,
    ADD COLUMN superseded_by_change_id uuid;

UPDATE leasing_charge c
SET cycle = l.cycle,
    monthly_rent = l.monthly_rent,
    billing_half_months = l.billing_half_months,
    full_period_start_date = c.period_start_date
FROM leasing_lease l
WHERE c.lease_id = l.id AND c.kind = 'rent';

ALTER TABLE leasing_charge
    ADD CONSTRAINT leasing_charge_superseded_by_change_id_fkey
        FOREIGN KEY (lease_id, superseded_by_change_id) REFERENCES leasing_lease_change(lease_id, id),
    ADD CONSTRAINT leasing_charge_terms_check CHECK (
        (kind = 'rent' AND cycle IS NOT NULL AND monthly_rent IS NOT NULL
            AND billing_half_months IS NOT NULL AND full_period_start_date IS NOT NULL)
        OR (kind = 'deposit' AND cycle IS NULL AND monthly_rent IS NULL
            AND billing_half_months IS NULL AND full_period_start_date IS NULL AND superseded_by_change_id IS NULL)
    ),
    ADD CONSTRAINT leasing_charge_billing_half_months_check CHECK (billing_half_months BETWEEN 1 AND CASE cycle
        WHEN 'annual' THEN 24 WHEN 'semiannual' THEN 12 WHEN 'quarterly' THEN 6 WHEN 'monthly' THEN 2 END),
    ADD CONSTRAINT leasing_charge_whole_yuan_check CHECK (monthly_rent % 2 = 0 OR billing_half_months % 2 = 0),
    DROP CONSTRAINT leasing_charge_amount_check,
    ADD CONSTRAINT leasing_charge_amount_check CHECK (amount >= 0),
    DROP CONSTRAINT leasing_charge_rent_period_excl,
    ADD CONSTRAINT leasing_charge_rent_period_excl EXCLUDE USING gist (
        lease_id WITH =, daterange(period_start_date, period_end_date, '[]') WITH &&
    ) WHERE (kind = 'rent' AND superseded_by_change_id IS NULL);

CREATE INDEX leasing_charge_superseded_by_change_id_idx ON leasing_charge (superseded_by_change_id)
    WHERE superseded_by_change_id IS NOT NULL;

COMMENT ON COLUMN leasing_charge.cycle IS '本期的繳法，押金為 NULL';
COMMENT ON COLUMN leasing_charge.monthly_rent IS '本期的月租金，整數元，押金為 NULL';
COMMENT ON COLUMN leasing_charge.billing_half_months IS '本期的計費月數，單位半個月，押金為 NULL';
COMMENT ON COLUMN leasing_charge.full_period_start_date IS '所屬完整一期的起日，押金為 NULL';
COMMENT ON COLUMN leasing_charge.superseded_by_change_id IS '取代本期的租約異動識別碼，未取代或押金為 NULL';

-- +goose StatementBegin
CREATE FUNCTION leasing_guard_charge_update() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.kind = 'rent' AND OLD.superseded_by_change_id IS NULL AND NEW.superseded_by_change_id IS NOT NULL
        AND (to_jsonb(OLD) - 'superseded_by_change_id') = (to_jsonb(NEW) - 'superseded_by_change_id') THEN
        -- The receipt check after locking the lease relies on READ COMMITTED,
        -- where each statement gets a fresh snapshot. Do not supersede charges
        -- under REPEATABLE READ or SERIALIZABLE.
        PERFORM 1 FROM leasing_lease WHERE id = OLD.lease_id FOR NO KEY UPDATE;
        IF NOT EXISTS (
            SELECT 1 FROM leasing_receipt r
            WHERE r.charge_id = OLD.id
              AND NOT EXISTS (SELECT 1 FROM leasing_receipt_void v WHERE v.receipt_id = r.id)
        ) THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION '% is not allowed on %', TG_OP, TG_TABLE_NAME
        USING CONSTRAINT = TG_NAME;
END;
$$;
-- +goose StatementEnd

COMMENT ON FUNCTION leasing_guard_charge_update() IS '觸發函式，只允許將沒有未作廢收款的租金期別標記為已取代一次';

CREATE TRIGGER leasing_charge_no_update
    BEFORE UPDATE ON leasing_charge
    FOR EACH ROW EXECUTE FUNCTION leasing_guard_charge_update();

CREATE OR REPLACE VIEW leasing_charge_balance AS
WITH balances AS (
    SELECT c.id AS charge_id,
           COALESCE(latest.new_amount, c.amount) AS amount_due,
           COALESCE(payments.received, 0)::numeric AS amount_received,
           COALESCE(payments.settled, false) AS is_settled
    FROM leasing_charge c
    LEFT JOIN LATERAL (
        SELECT a.new_amount
        FROM leasing_charge_adjustment a
        WHERE a.charge_id = c.id
        ORDER BY a.id DESC
        LIMIT 1
    ) latest ON true
    CROSS JOIN LATERAL (
        -- Voiding another receipt can cancel a settlement without voiding its payment.
        SELECT sum(r.amount) AS received,
               bool_or(r.is_settlement AND NOT EXISTS (
                   SELECT 1 FROM leasing_receipt_void v WHERE v.canceled_settlement_id = r.id
               )) AS settled
        FROM leasing_receipt r
        WHERE r.charge_id = c.id
          AND NOT EXISTS (SELECT 1 FROM leasing_receipt_void v WHERE v.receipt_id = r.id)
    ) payments
    WHERE c.superseded_by_change_id IS NULL
)
SELECT charge_id, amount_due, amount_received,
       (CASE WHEN is_settled THEN 0 ELSE amount_due - amount_received END)::numeric AS amount_outstanding,
       is_settled
FROM balances;

COMMENT ON VIEW leasing_charge_balance IS '未被取代的收款項目之應繳、已收、未收與結清狀態';
COMMENT ON COLUMN leasing_charge_balance.charge_id IS '收款項目識別碼';
COMMENT ON COLUMN leasing_charge_balance.amount_due IS '最後一次調整後的應繳金額，未調整時為原金額，整數元';
COMMENT ON COLUMN leasing_charge_balance.amount_received IS '未作廢收款的合計，整數元';
COMMENT ON COLUMN leasing_charge_balance.amount_outstanding IS '應繳減已收，已結清時為 0，整數元';
COMMENT ON COLUMN leasing_charge_balance.is_settled IS '是否有仍生效的「以此金額結清」紀錄';

-- +goose Down
-- The previous schema cannot represent change history. Never discard it silently.
LOCK TABLE leasing_lease_change IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM leasing_lease_change) THEN
        RAISE EXCEPTION 'Cannot downgrade while lease changes exist';
    END IF;
END;
$$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW leasing_charge_balance AS
WITH balances AS (
    SELECT c.id AS charge_id,
           COALESCE(latest.new_amount, c.amount) AS amount_due,
           COALESCE(payments.received, 0)::numeric AS amount_received,
           COALESCE(payments.settled, false) AS is_settled
    FROM leasing_charge c
    LEFT JOIN LATERAL (
        SELECT a.new_amount
        FROM leasing_charge_adjustment a
        WHERE a.charge_id = c.id
        ORDER BY a.id DESC
        LIMIT 1
    ) latest ON true
    CROSS JOIN LATERAL (
        -- Voiding another receipt can cancel a settlement without voiding its payment.
        SELECT sum(r.amount) AS received,
               bool_or(r.is_settlement AND NOT EXISTS (
                   SELECT 1 FROM leasing_receipt_void v WHERE v.canceled_settlement_id = r.id
               )) AS settled
        FROM leasing_receipt r
        WHERE r.charge_id = c.id
          AND NOT EXISTS (SELECT 1 FROM leasing_receipt_void v WHERE v.receipt_id = r.id)
    ) payments
)
SELECT charge_id, amount_due, amount_received,
       (CASE WHEN is_settled THEN 0 ELSE amount_due - amount_received END)::numeric AS amount_outstanding,
       is_settled
FROM balances;

COMMENT ON VIEW leasing_charge_balance IS '各收款項目的應繳、已收、未收與結清狀態';

DROP TRIGGER leasing_charge_no_update ON leasing_charge;
DROP FUNCTION leasing_guard_charge_update();

ALTER TABLE leasing_charge
    DROP CONSTRAINT leasing_charge_rent_period_excl,
    ADD CONSTRAINT leasing_charge_rent_period_excl EXCLUDE USING gist (
        lease_id WITH =, daterange(period_start_date, period_end_date, '[]') WITH &&
    ) WHERE (kind = 'rent'),
    DROP CONSTRAINT leasing_charge_amount_check,
    ADD CONSTRAINT leasing_charge_amount_check CHECK (amount > 0),
    DROP COLUMN superseded_by_change_id,
    DROP COLUMN full_period_start_date,
    DROP COLUMN billing_half_months,
    DROP COLUMN monthly_rent,
    DROP COLUMN cycle;

CREATE TRIGGER leasing_charge_no_update
    BEFORE UPDATE ON leasing_charge
    FOR EACH STATEMENT EXECUTE FUNCTION leasing_reject_payment_change();

DROP TABLE leasing_lease_change;

COMMENT ON FUNCTION leasing_reject_payment_change() IS '觸發函式，拒絕更新收款項目，以及更新、刪除或清空收款紀錄、收款作廢紀錄與應繳金額調整紀錄';
