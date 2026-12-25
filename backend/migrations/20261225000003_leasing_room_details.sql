-- +goose Up
-- One row per room and cycle. billing_half_months counts half months, so 23
-- is 11.5 months. The amount due per period is the monthly rent times the
-- months, so either the rent or the half months must be even (LEASE-021).
CREATE TABLE leasing_room_rent (
    room_id             uuid NOT NULL REFERENCES leasing_room(id) ON DELETE CASCADE,
    cycle               text NOT NULL CHECK (cycle IN ('annual', 'semiannual', 'quarterly', 'monthly')),
    monthly_rent        integer NOT NULL CHECK (monthly_rent > 0),
    billing_half_months integer NOT NULL,
    source_system       text,
    legacy_id           text,
    PRIMARY KEY (room_id, cycle),
    CONSTRAINT leasing_room_rent_billing_half_months_check CHECK (billing_half_months BETWEEN 1 AND CASE cycle
        WHEN 'annual' THEN 24 WHEN 'semiannual' THEN 12 WHEN 'quarterly' THEN 6 WHEN 'monthly' THEN 2 END),
    CONSTRAINT leasing_room_rent_whole_yuan_check CHECK (monthly_rent % 2 = 0 OR billing_half_months % 2 = 0)
);

COMMENT ON TABLE leasing_room_rent IS '房間的繳法，一個房間每種繳法最多一列';
COMMENT ON COLUMN leasing_room_rent.room_id IS '房間識別碼';
COMMENT ON COLUMN leasing_room_rent.cycle IS '繳法，annual 為年繳、semiannual 為半年繳、quarterly 為季繳、monthly 為月繳';
COMMENT ON COLUMN leasing_room_rent.monthly_rent IS '月租金，整數元';
COMMENT ON COLUMN leasing_room_rent.billing_half_months IS '計費月數，單位半個月，不超過該繳法的 12、6、3、1 個月';
COMMENT ON COLUMN leasing_room_rent.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_room_rent.legacy_id IS '對照資料在舊系統的編號';

CREATE TABLE leasing_room_facility (
    room_id       uuid NOT NULL REFERENCES leasing_room(id) ON DELETE CASCADE,
    facility_id   uuid NOT NULL REFERENCES leasing_facility(id) ON DELETE NO ACTION NOT DEFERRABLE,
    source_system text,
    legacy_id     text,
    PRIMARY KEY (room_id, facility_id)
);

CREATE INDEX leasing_room_facility_facility_id_idx ON leasing_room_facility (facility_id);

COMMENT ON TABLE leasing_room_facility IS '房間勾選的設備';
COMMENT ON COLUMN leasing_room_facility.room_id IS '房間識別碼';
COMMENT ON COLUMN leasing_room_facility.facility_id IS '設備識別碼';
COMMENT ON COLUMN leasing_room_facility.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_room_facility.legacy_id IS '對照資料在舊系統的編號';

ALTER TABLE leasing_room ADD COLUMN notes text CHECK (char_length(notes) BETWEEN 1 AND 2000);

COMMENT ON COLUMN leasing_room.notes IS '房間備註，未填為 NULL';

-- +goose Down
ALTER TABLE leasing_room DROP COLUMN notes;
DROP TABLE leasing_room_facility;
DROP TABLE leasing_room_rent;
