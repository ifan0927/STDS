-- Never merged: proves that CI fails when a column is added without running
-- make generate (issue #41).

-- +goose Up
ALTER TABLE platform_email_outbox ADD COLUMN probe text;
COMMENT ON COLUMN platform_email_outbox.probe IS '驗證用欄位，不合併';

-- +goose Down
ALTER TABLE platform_email_outbox DROP COLUMN probe;
