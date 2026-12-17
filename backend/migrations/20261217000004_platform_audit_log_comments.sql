-- +goose Up
COMMENT ON COLUMN platform_audit_log.id       IS '稽核紀錄流水號，由資料庫產生，依寫入順序遞增';
COMMENT ON COLUMN platform_audit_log.actor_id IS '執行者：使用者識別碼；由系統自動執行時為 system:<來源>，例如初始管理員授權為 system:bootstrap';
COMMENT ON COLUMN platform_audit_log.action   IS '操作名稱，格式 <模組>.<資源>.<動作>：use case 寫入權限矩陣中的操作（例如 billing.invoice.void）；use case 以外的系統操作另有定義（例如初始管理員授權 platform.admin.bootstrap）';

-- +goose Down
COMMENT ON COLUMN platform_audit_log.id       IS NULL;
COMMENT ON COLUMN platform_audit_log.actor_id IS '執行者的使用者識別碼';
COMMENT ON COLUMN platform_audit_log.action   IS '權限矩陣中的操作名稱，例如 billing.invoice.void';
