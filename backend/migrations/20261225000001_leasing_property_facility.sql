-- +goose Up
CREATE TABLE leasing_property_facility (
    property_id   uuid NOT NULL REFERENCES leasing_property(id) ON DELETE CASCADE,
    facility_id   uuid NOT NULL REFERENCES leasing_facility(id) ON DELETE NO ACTION NOT DEFERRABLE,
    source_system text,
    legacy_id     text,
    PRIMARY KEY (property_id, facility_id)
);

CREATE INDEX leasing_property_facility_facility_id_idx ON leasing_property_facility (facility_id);

COMMENT ON TABLE leasing_property_facility IS '物業勾選的公共設施';
COMMENT ON COLUMN leasing_property_facility.property_id IS '物業識別碼';
COMMENT ON COLUMN leasing_property_facility.facility_id IS '公共設施識別碼';
COMMENT ON COLUMN leasing_property_facility.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_property_facility.legacy_id IS '對照資料在舊系統的編號';

-- +goose Down
DROP TABLE leasing_property_facility;
