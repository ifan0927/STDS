-- +goose Up
ALTER TABLE leasing_lease
    ADD COLUMN voided_by uuid REFERENCES platform_user(id),
    ADD COLUMN voided_at timestamptz,
    ADD COLUMN void_reason text,
    ADD CONSTRAINT leasing_lease_void_check CHECK (
        (voided_by IS NULL AND voided_at IS NULL AND void_reason IS NULL)
        OR (voided_by IS NOT NULL AND voided_at IS NOT NULL AND void_reason IS NOT NULL
            AND char_length(regexp_replace(void_reason, '^[[:space:]　]+|[[:space:]　]+$', '', 'g')) BETWEEN 1 AND 200)
    ),
    DROP CONSTRAINT leasing_lease_room_period_excl;

ALTER TABLE leasing_lease ADD CONSTRAINT leasing_lease_room_period_excl EXCLUDE USING gist (
    room_id WITH =, daterange(start_date, end_date, '[]') WITH &&
) WHERE (voided_at IS NULL);

CREATE INDEX leasing_lease_voided_by_idx ON leasing_lease (voided_by) WHERE voided_by IS NOT NULL;
CREATE INDEX leasing_lease_room_voided_at_idx ON leasing_lease (room_id, voided_at DESC, id)
    WHERE voided_at IS NOT NULL;

COMMENT ON COLUMN leasing_lease.voided_by IS '作廢人的使用者識別碼';
COMMENT ON COLUMN leasing_lease.voided_at IS '作廢時間（UTC），未作廢時為 NULL';
COMMENT ON COLUMN leasing_lease.void_reason IS '作廢原因，去掉首尾空白後為 1 到 200 字';

-- +goose StatementBegin
CREATE FUNCTION leasing_preserve_lease_void() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.voided_at IS NOT NULL AND (OLD.voided_by, OLD.voided_at, OLD.void_reason)
        IS DISTINCT FROM (NEW.voided_by, NEW.voided_at, NEW.void_reason) THEN
        RAISE EXCEPTION 'Cannot change a lease void' USING CONSTRAINT = TG_NAME;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

COMMENT ON FUNCTION leasing_preserve_lease_void() IS '禁止取消租約作廢或改寫作廢紀錄';
CREATE TRIGGER leasing_lease_void_immutable
    BEFORE UPDATE ON leasing_lease
    FOR EACH ROW EXECUTE FUNCTION leasing_preserve_lease_void();

-- +goose Down
-- The previous schema cannot retain voids or represent overlapping replacements.
LOCK TABLE leasing_lease IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM leasing_lease WHERE voided_at IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot downgrade while voided leases exist';
    END IF;
END;
$$;
-- +goose StatementEnd

DROP TRIGGER leasing_lease_void_immutable ON leasing_lease;
DROP FUNCTION leasing_preserve_lease_void();
ALTER TABLE leasing_lease
    DROP CONSTRAINT leasing_lease_room_period_excl,
    DROP COLUMN voided_by,
    DROP COLUMN voided_at,
    DROP COLUMN void_reason;
ALTER TABLE leasing_lease ADD CONSTRAINT leasing_lease_room_period_excl EXCLUDE USING gist (
    room_id WITH =, daterange(start_date, end_date, '[]') WITH &&
);
