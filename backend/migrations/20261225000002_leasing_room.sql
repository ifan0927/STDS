-- +goose Up
-- Room numbers compare digits by value: numbers starting with a digit come
-- first, then Latin letters, then Chinese.
CREATE COLLATION leasing_room_number (provider = icu, locale = 'und-u-kn');

-- The trim set contains U+0020 and U+3000.
CREATE TABLE leasing_room (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    property_id     uuid NOT NULL REFERENCES leasing_property(id) ON DELETE RESTRICT,
    number          text NOT NULL CHECK (number = btrim(number, ' 　') AND char_length(number) BETWEEN 1 AND 20),
    type            text NOT NULL CHECK (type IN ('suite', 'shared', 'apartment', 'house', 'parking')),
    floor           text CHECK (floor = btrim(floor, ' 　') AND char_length(floor) BETWEEN 1 AND 10),
    area_hundredths integer CHECK (area_hundredths > 0),
    status          text NOT NULL DEFAULT 'rentable' CHECK (status IN ('rentable', 'inactive')),
    source_system   text,
    legacy_id       text
);

CREATE UNIQUE INDEX leasing_room_property_id_lower_number_key ON leasing_room (property_id, lower(number));

COMMENT ON TABLE leasing_room IS '租賃房間';
COMMENT ON COLUMN leasing_room.id IS '房間識別碼';
COMMENT ON COLUMN leasing_room.property_id IS '所屬物業的識別碼';
COMMENT ON COLUMN leasing_room.number IS '房號，同一物業內不分大小寫不可重複';
COMMENT ON COLUMN leasing_room.type IS '房型，suite 為套房、shared 為雅房、apartment 為公寓、house 為透天、parking 為車位';
COMMENT ON COLUMN leasing_room.floor IS '樓層，未填為 NULL';
COMMENT ON COLUMN leasing_room.area_hundredths IS '坪數，單位 0.01 坪，未填為 NULL';
COMMENT ON COLUMN leasing_room.status IS '房間狀態，rentable 為可出租，inactive 為已停用';
COMMENT ON COLUMN leasing_room.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_room.legacy_id IS '房間在舊系統的編號';

-- +goose Down
DROP TABLE leasing_room;
DROP COLLATION leasing_room_number;
