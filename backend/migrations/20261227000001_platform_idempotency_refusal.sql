-- +goose Up
ALTER TABLE platform_idempotency_key
    ADD COLUMN refused boolean NOT NULL DEFAULT false,
    ALTER COLUMN request_hash DROP NOT NULL,
    ALTER COLUMN result DROP NOT NULL,
    ADD CONSTRAINT idempotency_outcome CHECK (
        refused = (request_hash IS NULL) AND refused = (result IS NULL)
    );

COMMENT ON TABLE platform_idempotency_key IS '冪等鍵：保存成功結果或業務拒絕標記';
COMMENT ON COLUMN platform_idempotency_key.refused IS '操作遭拒後鍵已作廢，不保存輸入雜湊與結果';
COMMENT ON COLUMN platform_idempotency_key.created_at IS '保存成功結果或拒絕標記的時間（UTC）';

-- +goose Down
DELETE FROM platform_idempotency_key WHERE refused;
ALTER TABLE platform_idempotency_key
    DROP CONSTRAINT idempotency_outcome,
    DROP COLUMN refused,
    ALTER COLUMN request_hash SET NOT NULL,
    ALTER COLUMN result SET NOT NULL;

COMMENT ON TABLE platform_idempotency_key IS '冪等鍵：帶冪等鍵執行成功的 use case 與其結果';
COMMENT ON COLUMN platform_idempotency_key.created_at IS '執行成功的時間（UTC）';
