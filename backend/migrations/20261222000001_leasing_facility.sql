-- +goose Up
CREATE TABLE leasing_facility (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    category      text NOT NULL CHECK (category IN ('room', 'public')),
    name          text NOT NULL CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 20),
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    source_system text,
    legacy_id     text,
    UNIQUE (category, name)
);

COMMENT ON TABLE leasing_facility IS '設施項目，同一份清單內名稱唯一';
COMMENT ON COLUMN leasing_facility.id IS '設施項目識別碼';
COMMENT ON COLUMN leasing_facility.category IS '所屬清單，room 為房間設備，public 為公共設施';
COMMENT ON COLUMN leasing_facility.name IS '項目名稱';
COMMENT ON COLUMN leasing_facility.status IS '狀態，active 為使用中，inactive 為已停用';
COMMENT ON COLUMN leasing_facility.source_system IS '搬遷資料的來源系統';
COMMENT ON COLUMN leasing_facility.legacy_id IS '項目在舊系統的編號';

INSERT INTO leasing_facility (category, name) VALUES
    ('room', '床組'), ('room', '衣櫥'), ('room', '書桌'), ('room', '椅子'),
    ('room', '矮櫃'), ('room', '電視'), ('room', '冷氣'),
    ('public', '網路設備'), ('public', '門禁設備'), ('public', '監視設備'),
    ('public', '有線電視'), ('public', '消防設備'), ('public', '自來水'),
    ('public', '電力照明'), ('public', '開飲機'), ('public', '洗衣機'),
    ('public', '冷氣機'), ('public', '傢俱設備'), ('public', '鐵捲門'),
    ('public', '鋁門窗'), ('public', '電梯'), ('public', '其他');

-- +goose Down
DROP TABLE leasing_facility;
