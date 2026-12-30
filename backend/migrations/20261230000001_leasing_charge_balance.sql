-- +goose Up
ALTER TABLE leasing_receipt ADD COLUMN is_settlement boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN leasing_receipt.is_settlement IS '登記這筆收款時是否選擇以此金額結清';

CREATE TABLE leasing_receipt_void (
    id                     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    receipt_id             uuid NOT NULL UNIQUE REFERENCES leasing_receipt(id),
    voided_by              uuid NOT NULL REFERENCES platform_user(id),
    voided_at              timestamptz NOT NULL,
    reason                 text NOT NULL CHECK (
        char_length(regexp_replace(reason, '^[[:space:]　]+|[[:space:]　]+$', '', 'g')) BETWEEN 1 AND 200
    ),
    canceled_settlement_id uuid REFERENCES leasing_receipt(id),
    source_system          text,
    legacy_id              text
);

CREATE INDEX leasing_receipt_void_voided_by_idx ON leasing_receipt_void (voided_by);
CREATE INDEX leasing_receipt_void_canceled_settlement_id_idx ON leasing_receipt_void (canceled_settlement_id);

COMMENT ON TABLE leasing_receipt_void IS '收款作廢紀錄，每筆收款最多作廢一次，只能新增';
COMMENT ON COLUMN leasing_receipt_void.id IS '作廢紀錄識別碼';
COMMENT ON COLUMN leasing_receipt_void.receipt_id IS '被作廢的收款紀錄識別碼';
COMMENT ON COLUMN leasing_receipt_void.voided_by IS '作廢人的使用者識別碼';
COMMENT ON COLUMN leasing_receipt_void.voided_at IS '作廢時間（UTC）';
COMMENT ON COLUMN leasing_receipt_void.reason IS '作廢原因，去掉首尾空白後為 1 到 200 字';
COMMENT ON COLUMN leasing_receipt_void.canceled_settlement_id IS '這次作廢取消結清的收款紀錄識別碼，沒有取消結清時為空';
COMMENT ON COLUMN leasing_receipt_void.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_receipt_void.legacy_id IS '作廢紀錄在舊系統的編號';

CREATE TRIGGER leasing_receipt_void_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON leasing_receipt_void
    FOR EACH STATEMENT EXECUTE FUNCTION leasing_reject_payment_change();

CREATE TABLE leasing_charge_adjustment (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    charge_id       uuid NOT NULL REFERENCES leasing_charge(id),
    previous_amount bigint NOT NULL CHECK (previous_amount >= 0),
    new_amount      bigint NOT NULL CHECK (new_amount >= 0),
    adjusted_by     uuid NOT NULL REFERENCES platform_user(id),
    adjusted_at     timestamptz NOT NULL,
    source_system   text,
    legacy_id       text,
    CONSTRAINT leasing_charge_adjustment_amount_changed_check CHECK (new_amount <> previous_amount)
);

CREATE INDEX leasing_charge_adjustment_latest_idx ON leasing_charge_adjustment (charge_id, id DESC);
CREATE INDEX leasing_charge_adjustment_adjusted_by_idx ON leasing_charge_adjustment (adjusted_by);

COMMENT ON TABLE leasing_charge_adjustment IS '收款項目的應繳金額調整紀錄，只能新增';
COMMENT ON COLUMN leasing_charge_adjustment.id IS '調整紀錄的遞增序號，同一收款項目以序號最大者為最後一次調整';
COMMENT ON COLUMN leasing_charge_adjustment.charge_id IS '調整的收款項目識別碼';
COMMENT ON COLUMN leasing_charge_adjustment.previous_amount IS '調整前的應繳金額，整數元';
COMMENT ON COLUMN leasing_charge_adjustment.new_amount IS '調整後的應繳金額，整數元，0 表示該期不用收款';
COMMENT ON COLUMN leasing_charge_adjustment.adjusted_by IS '調整人的使用者識別碼';
COMMENT ON COLUMN leasing_charge_adjustment.adjusted_at IS '調整時間（UTC）';
COMMENT ON COLUMN leasing_charge_adjustment.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_charge_adjustment.legacy_id IS '調整紀錄在舊系統的編號';

CREATE TRIGGER leasing_charge_adjustment_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON leasing_charge_adjustment
    FOR EACH STATEMENT EXECUTE FUNCTION leasing_reject_payment_change();

COMMENT ON FUNCTION leasing_reject_payment_change() IS '觸發函式，拒絕更新收款項目，以及更新、刪除或清空收款紀錄、收款作廢紀錄與應繳金額調整紀錄';

CREATE VIEW leasing_charge_balance AS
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
COMMENT ON COLUMN leasing_charge_balance.charge_id IS '收款項目識別碼';
COMMENT ON COLUMN leasing_charge_balance.amount_due IS '最後一次調整後的應繳金額，未調整時為原金額，整數元';
COMMENT ON COLUMN leasing_charge_balance.amount_received IS '未作廢收款的合計，整數元';
COMMENT ON COLUMN leasing_charge_balance.amount_outstanding IS '應繳減已收，已結清時為 0，整數元';
COMMENT ON COLUMN leasing_charge_balance.is_settled IS '是否有仍生效的「以此金額結清」紀錄';

-- +goose Down
DROP VIEW leasing_charge_balance;
DROP TABLE leasing_charge_adjustment;
DROP TABLE leasing_receipt_void;
ALTER TABLE leasing_receipt DROP COLUMN is_settlement;

COMMENT ON FUNCTION leasing_reject_payment_change() IS '觸發函式，拒絕更新收款項目，以及更新、刪除或清空收款紀錄';
