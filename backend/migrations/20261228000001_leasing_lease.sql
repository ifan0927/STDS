-- +goose Up
-- GiST needs equality on UUIDs alongside overlap on date ranges.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE leasing_lease (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id             uuid NOT NULL REFERENCES leasing_room(id) ON DELETE NO ACTION NOT DEFERRABLE,
    tenant_id           uuid NOT NULL REFERENCES leasing_party(id) ON DELETE NO ACTION NOT DEFERRABLE,
    start_date          date NOT NULL,
    end_date            date NOT NULL,
    cycle               text NOT NULL CHECK (cycle IN ('annual', 'semiannual', 'quarterly', 'monthly')),
    monthly_rent        integer NOT NULL CHECK (monthly_rent > 0),
    billing_half_months integer NOT NULL,
    source_system       text,
    legacy_id           text,
    CONSTRAINT leasing_lease_dates_check CHECK (end_date >= start_date),
    CONSTRAINT leasing_lease_billing_half_months_check CHECK (billing_half_months BETWEEN 1 AND CASE cycle
        WHEN 'annual' THEN 24 WHEN 'semiannual' THEN 12 WHEN 'quarterly' THEN 6 WHEN 'monthly' THEN 2 END),
    CONSTRAINT leasing_lease_whole_yuan_check CHECK (monthly_rent % 2 = 0 OR billing_half_months % 2 = 0),
    CONSTRAINT leasing_lease_room_period_excl EXCLUDE USING gist (
        room_id WITH =, daterange(start_date, end_date, '[]') WITH &&
    )
);

CREATE INDEX leasing_lease_tenant_id_idx ON leasing_lease (tenant_id);

COMMENT ON TABLE leasing_lease IS '房間租約，保留簽約時的租金與繳法';
COMMENT ON COLUMN leasing_lease.id IS '租約識別碼';
COMMENT ON COLUMN leasing_lease.room_id IS '承租的房間識別碼';
COMMENT ON COLUMN leasing_lease.tenant_id IS '房客的客戶識別碼';
COMMENT ON COLUMN leasing_lease.start_date IS '起租日，當天計入租期';
COMMENT ON COLUMN leasing_lease.end_date IS '到期日，當天仍在租期內';
COMMENT ON COLUMN leasing_lease.cycle IS '繳法，annual 為年繳、semiannual 為半年繳、quarterly 為季繳、monthly 為月繳';
COMMENT ON COLUMN leasing_lease.monthly_rent IS '月租金，整數元';
COMMENT ON COLUMN leasing_lease.billing_half_months IS '計費月數，單位半個月，不超過該繳法的 12、6、3、1 個月';
COMMENT ON COLUMN leasing_lease.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_lease.legacy_id IS '租約在舊系統的編號';

-- A full year's rent can exceed the range of a single monthly rent.
CREATE TABLE leasing_charge (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lease_id          uuid NOT NULL REFERENCES leasing_lease(id) ON DELETE NO ACTION NOT DEFERRABLE,
    kind              text NOT NULL CHECK (kind IN ('rent', 'deposit')),
    period_start_date date,
    period_end_date   date,
    due_date          date NOT NULL,
    amount            bigint NOT NULL CHECK (amount > 0),
    source_system     text,
    legacy_id         text,
    CONSTRAINT leasing_charge_period_check CHECK (
        (kind = 'rent' AND period_start_date IS NOT NULL AND period_end_date IS NOT NULL
            AND period_end_date >= period_start_date)
        OR (kind = 'deposit' AND period_start_date IS NULL AND period_end_date IS NULL)
    ),
    CONSTRAINT leasing_charge_rent_period_excl EXCLUDE USING gist (
        lease_id WITH =, daterange(period_start_date, period_end_date, '[]') WITH &&
    ) WHERE (kind = 'rent')
);

CREATE UNIQUE INDEX leasing_charge_one_deposit_key ON leasing_charge (lease_id) WHERE kind = 'deposit';
CREATE INDEX leasing_charge_lease_id_idx ON leasing_charge (lease_id);

COMMENT ON TABLE leasing_charge IS '租約的收款項目，每期租金與押金分別記錄';
COMMENT ON COLUMN leasing_charge.id IS '收款項目識別碼';
COMMENT ON COLUMN leasing_charge.lease_id IS '所屬租約識別碼';
COMMENT ON COLUMN leasing_charge.kind IS '收款項目種類，rent 為租金、deposit 為押金';
COMMENT ON COLUMN leasing_charge.period_start_date IS '租金期別起日，含當天，押金為 NULL';
COMMENT ON COLUMN leasing_charge.period_end_date IS '租金期別訖日，含當天，押金為 NULL';
COMMENT ON COLUMN leasing_charge.due_date IS '應繳日';
COMMENT ON COLUMN leasing_charge.amount IS '應繳金額，整數元';
COMMENT ON COLUMN leasing_charge.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_charge.legacy_id IS '收款項目在舊系統的編號';

CREATE TABLE leasing_receipt (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    charge_id     uuid NOT NULL REFERENCES leasing_charge(id) ON DELETE NO ACTION NOT DEFERRABLE,
    amount        bigint NOT NULL CHECK (amount > 0),
    received_date date NOT NULL,
    method        text NOT NULL CHECK (method IN ('transfer', 'cash')),
    handled_by    uuid NOT NULL REFERENCES platform_user(id) ON DELETE NO ACTION NOT DEFERRABLE,
    recorded_at   timestamptz NOT NULL,
    source_system text,
    legacy_id     text
);

CREATE INDEX leasing_receipt_charge_id_idx ON leasing_receipt (charge_id);
CREATE INDEX leasing_receipt_handled_by_idx ON leasing_receipt (handled_by);

COMMENT ON TABLE leasing_receipt IS '租賃收款紀錄，只能新增';
COMMENT ON COLUMN leasing_receipt.id IS '收款紀錄識別碼';
COMMENT ON COLUMN leasing_receipt.charge_id IS '對應的收款項目識別碼';
COMMENT ON COLUMN leasing_receipt.amount IS '實收金額，整數元';
COMMENT ON COLUMN leasing_receipt.received_date IS '實際收款日期';
COMMENT ON COLUMN leasing_receipt.method IS '收款方式，transfer 為轉帳、cash 為現金';
COMMENT ON COLUMN leasing_receipt.handled_by IS '收款經手人的使用者識別碼';
COMMENT ON COLUMN leasing_receipt.recorded_at IS '登記時間（UTC）';
COMMENT ON COLUMN leasing_receipt.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_receipt.legacy_id IS '收款紀錄在舊系統的編號';

-- +goose StatementBegin
CREATE FUNCTION leasing_reject_payment_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is not allowed on %', TG_OP, TG_TABLE_NAME
        USING CONSTRAINT = TG_NAME;
END;
$$;
-- +goose StatementEnd

COMMENT ON FUNCTION leasing_reject_payment_change() IS '觸發函式，拒絕更新收款項目，以及更新、刪除或清空收款紀錄';

CREATE TRIGGER leasing_receipt_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON leasing_receipt
    FOR EACH STATEMENT EXECUTE FUNCTION leasing_reject_payment_change();

-- ADR 0040 forbids updates even to unpaid charges until adjustments exist.
CREATE TRIGGER leasing_charge_no_update
    BEFORE UPDATE ON leasing_charge
    FOR EACH STATEMENT EXECUTE FUNCTION leasing_reject_payment_change();

-- +goose Down
-- Keep btree_gist: it may have been installed before this migration.
DROP TABLE leasing_receipt;
DROP TABLE leasing_charge;
DROP TABLE leasing_lease;
DROP FUNCTION leasing_reject_payment_change();
