-- +goose Up
-- Probe merged migration immutability.
CREATE TABLE platform_audit_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at timestamptz NOT NULL,
    actor_id    text        NOT NULL CHECK (actor_id <> ''),
    action      text        NOT NULL CHECK (action <> ''),
    target_type text        NOT NULL DEFAULT '',
    target_id   text        NOT NULL DEFAULT ''
);

COMMENT ON TABLE  platform_audit_log             IS '稽核紀錄：帳務與狀態變更的 use case 每次成功執行寫一筆。只新增，不可修改或刪除。';
COMMENT ON COLUMN platform_audit_log.occurred_at IS '執行時間（UTC）';
COMMENT ON COLUMN platform_audit_log.actor_id    IS '執行者的使用者識別碼';
COMMENT ON COLUMN platform_audit_log.action      IS '權限矩陣中的操作名稱，例如 billing.invoice.void';
COMMENT ON COLUMN platform_audit_log.target_type IS '受影響資料的種類，例如 invoice';
COMMENT ON COLUMN platform_audit_log.target_id   IS '受影響資料的識別碼';

CREATE INDEX platform_audit_log_target_idx ON platform_audit_log (target_type, target_id);

-- +goose StatementBegin
CREATE FUNCTION platform_reject_modification() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

COMMENT ON FUNCTION platform_reject_modification() IS '觸發函式：拒絕修改或刪除只新增的資料表';

CREATE TRIGGER platform_audit_log_no_update_delete
    BEFORE UPDATE OR DELETE ON platform_audit_log
    FOR EACH ROW EXECUTE FUNCTION platform_reject_modification();

CREATE TRIGGER platform_audit_log_no_truncate
    BEFORE TRUNCATE ON platform_audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION platform_reject_modification();

-- +goose Down
DROP TABLE platform_audit_log;
DROP FUNCTION platform_reject_modification();
