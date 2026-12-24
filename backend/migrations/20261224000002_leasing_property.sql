-- +goose Up
-- The trim set contains U+0020 and U+3000.
CREATE TABLE leasing_property (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name           text NOT NULL CHECK (name = btrim(name, ' 　') AND char_length(name) BETWEEN 1 AND 50),
    short_name     text CHECK (short_name = btrim(short_name, ' 　') AND char_length(short_name) BETWEEN 1 AND 10),
    address        text NOT NULL CHECK (address = btrim(address, ' 　') AND char_length(address) BETWEEN 1 AND 100),
    landlord_id    uuid NOT NULL REFERENCES leasing_party(id) ON DELETE RESTRICT,
    contact_id     uuid REFERENCES leasing_party(id) ON DELETE RESTRICT CHECK (contact_id <> landlord_id),
    facility_notes text CHECK (char_length(facility_notes) BETWEEN 1 AND 2000),
    notes          text CHECK (char_length(notes) BETWEEN 1 AND 2000),
    status         text NOT NULL DEFAULT 'managed' CHECK (status IN ('managed', 'ended')),
    source_system  text,
    legacy_id      text
);

CREATE UNIQUE INDEX leasing_property_lower_name_key ON leasing_property (lower(name));
CREATE UNIQUE INDEX leasing_property_lower_short_name_key ON leasing_property (lower(short_name));
CREATE INDEX leasing_property_landlord_id_idx ON leasing_property (landlord_id);
CREATE INDEX leasing_property_contact_id_idx ON leasing_property (contact_id);

COMMENT ON TABLE leasing_property IS '租賃物業';
COMMENT ON COLUMN leasing_property.id IS '物業識別碼';
COMMENT ON COLUMN leasing_property.name IS '物業名稱';
COMMENT ON COLUMN leasing_property.short_name IS '物業簡稱，未填時以名稱顯示';
COMMENT ON COLUMN leasing_property.address IS '物業地址';
COMMENT ON COLUMN leasing_property.landlord_id IS '房東的客戶識別碼';
COMMENT ON COLUMN leasing_property.contact_id IS '聯絡人的客戶識別碼，未填時由房東擔任';
COMMENT ON COLUMN leasing_property.facility_notes IS '設施備註';
COMMENT ON COLUMN leasing_property.notes IS '物業備註';
COMMENT ON COLUMN leasing_property.status IS '代管狀態，managed 為代管中，ended 為已結束代管';
COMMENT ON COLUMN leasing_property.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_property.legacy_id IS '物業在舊系統的編號';

-- +goose Down
DROP TABLE leasing_property;
