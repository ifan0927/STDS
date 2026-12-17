-- +goose Up
CREATE TABLE platform_user (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email          text        NOT NULL UNIQUE CHECK (email = lower(email) AND email LIKE '%_@_%'),
    google_subject text        UNIQUE,
    display_name   text        NOT NULL DEFAULT '',
    is_active      boolean     NOT NULL DEFAULT true,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL,
    source_system  text,
    legacy_id      text,
    UNIQUE (source_system, legacy_id),
    CHECK ((source_system IS NULL) = (legacy_id IS NULL))
);

COMMENT ON TABLE  platform_user                IS '使用者：公司內部人員。以 Google Workspace 帳號登入，權限由角色決定';
COMMENT ON COLUMN platform_user.id             IS '使用者識別碼（UUID），由資料庫產生';
COMMENT ON COLUMN platform_user.email          IS '公司 Google Workspace 的 email，一律小寫';
COMMENT ON COLUMN platform_user.google_subject IS 'Google 帳號的固定識別碼（ID token 的 sub）；第一次登入時寫入，之後以它比對同一個人';
COMMENT ON COLUMN platform_user.display_name   IS '顯示名稱，登入時由 Google 帳號更新';
COMMENT ON COLUMN platform_user.is_active      IS '停用後無法登入，既有登入狀態立即失效';
COMMENT ON COLUMN platform_user.created_at     IS '建立時間（UTC）';
COMMENT ON COLUMN platform_user.updated_at     IS '最後修改時間（UTC）';
COMMENT ON COLUMN platform_user.source_system  IS '搬遷來源系統；系統內建立的資料為 NULL';
COMMENT ON COLUMN platform_user.legacy_id      IS '來源系統中的編號；系統內建立的資料為 NULL';

CREATE TABLE platform_user_role (
    user_id    uuid        NOT NULL REFERENCES platform_user (id),
    role       text        NOT NULL CHECK (role ~ '^[a-z][a-z_]*$'),
    granted_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, role)
);

COMMENT ON TABLE  platform_user_role            IS '角色指派：誰擔任什麼角色。角色能做什麼由程式中的權限矩陣決定';
COMMENT ON COLUMN platform_user_role.user_id    IS '使用者';
COMMENT ON COLUMN platform_user_role.role       IS '角色代碼，例如 admin';
COMMENT ON COLUMN platform_user_role.granted_at IS '指派時間（UTC）';

CREATE TABLE platform_admin_bootstrap (
    singleton    boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    user_id      uuid        NOT NULL REFERENCES platform_user (id),
    completed_at timestamptz NOT NULL
);

COMMENT ON TABLE  platform_admin_bootstrap              IS '初始管理員機制的完成紀錄，最多一列。有這一列之後，BOOTSTRAP_ADMIN_EMAILS 不再授予任何角色，即使所有管理員都已停用或移除';
COMMENT ON COLUMN platform_admin_bootstrap.singleton    IS '固定為 true，讓這張表最多只有一列';
COMMENT ON COLUMN platform_admin_bootstrap.user_id      IS '經由初始管理員機制成為管理員的使用者';
COMMENT ON COLUMN platform_admin_bootstrap.completed_at IS '授予管理員的時間（UTC）';

CREATE TABLE platform_google_token (
    user_id                 uuid        PRIMARY KEY REFERENCES platform_user (id),
    refresh_token_encrypted bytea       NOT NULL,
    updated_at              timestamptz NOT NULL
);

COMMENT ON TABLE  platform_google_token                         IS 'Google refresh token，用來定期確認 Google 帳號仍有效（帳號停用後登入狀態隨之失效）';
COMMENT ON COLUMN platform_google_token.user_id                 IS '使用者';
COMMENT ON COLUMN platform_google_token.refresh_token_encrypted IS 'AES-256-GCM 加密後的 refresh token；金鑰不在資料庫';
COMMENT ON COLUMN platform_google_token.updated_at              IS '最後更新時間（UTC）';

CREATE TABLE platform_session (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash  bytea       NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    user_id     uuid        NOT NULL REFERENCES platform_user (id),
    provider    text        NOT NULL CHECK (provider IN ('google', 'test')),
    created_at  timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    verified_at timestamptz NOT NULL,
    revoked_at  timestamptz,
    CONSTRAINT platform_session_max_age
        CHECK (expires_at > created_at AND expires_at <= created_at + interval '8 hours')
);

COMMENT ON TABLE  platform_session              IS '登入狀態。瀏覽器 cookie 存隨機 token，資料庫只存它的雜湊';
COMMENT ON COLUMN platform_session.id           IS 'session 識別碼（UUID），由資料庫產生；不是 cookie 中的 token';
COMMENT ON COLUMN platform_session.token_hash   IS 'cookie token 的 SHA-256';
COMMENT ON COLUMN platform_session.user_id      IS '使用者';
COMMENT ON COLUMN platform_session.provider     IS '登入方式：google，或只在測試環境存在的 test（測試用登入替身）';
COMMENT ON COLUMN platform_session.created_at   IS '登入時間（UTC）';
COMMENT ON COLUMN platform_session.expires_at   IS '絕對到期時間（UTC），登入後 8 小時';
COMMENT ON COLUMN platform_session.last_seen_at IS '最後一次使用時間（UTC）；閒置超過 1 小時即失效';
COMMENT ON COLUMN platform_session.verified_at  IS '最後一次向 Google 確認帳號仍有效的時間（UTC）；每 15 分鐘確認一次';
COMMENT ON COLUMN platform_session.revoked_at   IS '登出或被撤銷的時間（UTC）；NULL 表示仍有效';

CREATE INDEX platform_session_user_idx ON platform_session (user_id) WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE platform_session;
DROP TABLE platform_google_token;
DROP TABLE platform_admin_bootstrap;
DROP TABLE platform_user_role;
DROP TABLE platform_user;
