-- +goose Up
CREATE TABLE platform_idempotency_key (
    actor_id              text        NOT NULL CHECK (actor_id <> ''),
    key                   text        NOT NULL CHECK (length(key) BETWEEN 1 AND 200),
    request_hash          text        NOT NULL CHECK (request_hash <> ''),
    response_status       integer     CHECK (response_status BETWEEN 100 AND 599),
    response_content_type text,
    response_body         bytea,
    created_at            timestamptz NOT NULL,
    PRIMARY KEY (actor_id, key),
    CHECK ((response_status IS NULL) = (response_body IS NULL))
);

COMMENT ON TABLE  platform_idempotency_key                       IS '冪等鍵：帶 Idempotency-Key 的請求與其回應，重送時回放同一個回應';
COMMENT ON COLUMN platform_idempotency_key.actor_id              IS '送出請求的使用者識別碼；同一個鍵只在同一位使用者內有效';
COMMENT ON COLUMN platform_idempotency_key.key                   IS '用戶端產生的 Idempotency-Key 標頭值';
COMMENT ON COLUMN platform_idempotency_key.request_hash          IS '請求方法、路徑與內容的 SHA-256，用來偵測同一個鍵被拿去送不同的請求';
COMMENT ON COLUMN platform_idempotency_key.response_status       IS '回應狀態碼；NULL 表示請求仍在處理中';
COMMENT ON COLUMN platform_idempotency_key.response_content_type IS '回應的 Content-Type';
COMMENT ON COLUMN platform_idempotency_key.response_body         IS '回應內容；NULL 表示請求仍在處理中';
COMMENT ON COLUMN platform_idempotency_key.created_at            IS '第一次收到請求的時間（UTC）';

-- +goose Down
DROP TABLE platform_idempotency_key;
