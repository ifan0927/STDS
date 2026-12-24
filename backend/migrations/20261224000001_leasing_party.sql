-- +goose Up
CREATE COLLATION leasing_party_stroke (provider = icu, locale = 'zh-Hant-u-co-stroke');

CREATE TABLE leasing_party (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    category      text NOT NULL CHECK (category IN ('person', 'company')),
    name          text COLLATE leasing_party_stroke NOT NULL
                  CHECK (name = btrim(name, ' 　') AND char_length(name) BETWEEN 1 AND 50),
    source_system text,
    legacy_id     text
);

COMMENT ON TABLE leasing_party IS '租賃客戶，允許同名';
COMMENT ON COLUMN leasing_party.id IS '客戶識別碼';
COMMENT ON COLUMN leasing_party.category IS '客戶類別，person 為個人，company 為公司';
COMMENT ON COLUMN leasing_party.name IS '客戶名稱，依繁體中文筆畫排序';
COMMENT ON COLUMN leasing_party.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_party.legacy_id IS '客戶在舊系統的編號';

CREATE TABLE leasing_party_phone (
    party_id      uuid NOT NULL REFERENCES leasing_party(id) ON DELETE CASCADE,
    position      smallint NOT NULL CHECK (position BETWEEN 1 AND 5),
    number        text NOT NULL CHECK (number ~ '^[0123456789#-]{1,20}$'),
    source_system text,
    legacy_id     text,
    PRIMARY KEY (party_id, position)
);

COMMENT ON TABLE leasing_party_phone IS '租賃客戶的電話';
COMMENT ON COLUMN leasing_party_phone.party_id IS '所屬客戶識別碼';
COMMENT ON COLUMN leasing_party_phone.position IS '電話順序，從 1 到 5';
COMMENT ON COLUMN leasing_party_phone.number IS '電話號碼，保留連字號與分機符號';
COMMENT ON COLUMN leasing_party_phone.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_party_phone.legacy_id IS '電話在舊系統的編號';

-- +goose Down
DROP TABLE leasing_party_phone;
DROP TABLE leasing_party;
DROP COLLATION leasing_party_stroke;
