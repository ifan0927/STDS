-- +goose Up
-- Idempotency keys are now written in the same transaction as the use case
-- they protect and hold the use case result instead of an HTTP response, so
-- the table is rebuilt. A key is never stored as "in progress" any more:
-- a running request holds a transaction-level advisory lock instead, which
-- PostgreSQL releases when the transaction ends for any reason.
-- No operation has accepted idempotency keys so far, so the table is empty.
DROP TABLE platform_idempotency_key;

CREATE TABLE platform_idempotency_key (
    actor_id     text        NOT NULL CHECK (actor_id <> ''),
    key          text        NOT NULL CHECK (length(key) BETWEEN 1 AND 200),
    action       text        NOT NULL CHECK (action <> ''),
    request_hash text        NOT NULL CHECK (request_hash <> ''),
    result       jsonb       NOT NULL,
    created_at   timestamptz NOT NULL,
    PRIMARY KEY (actor_id, key)
);

COMMENT ON TABLE  platform_idempotency_key              IS '冪等鍵：帶冪等鍵執行成功的 use case 與其結果。與該 use case 的資料變更在同一個交易寫入，因此有這一列就代表變更已生效；重送時回傳同一個結果，不再執行';
COMMENT ON COLUMN platform_idempotency_key.actor_id     IS '執行者的使用者識別碼；同一個鍵只在同一位使用者內有效';
COMMENT ON COLUMN platform_idempotency_key.key          IS '用戶端產生的冪等鍵（Idempotency-Key 標頭值）';
COMMENT ON COLUMN platform_idempotency_key.action       IS '執行的 use case，權限矩陣中的操作名稱';
COMMENT ON COLUMN platform_idempotency_key.request_hash IS '操作名稱與輸入內容的 SHA-256，用來偵測同一個鍵被拿去送不同的請求';
COMMENT ON COLUMN platform_idempotency_key.result       IS 'use case 的執行結果（JSON），重送時原樣回傳';
COMMENT ON COLUMN platform_idempotency_key.created_at   IS '執行成功的時間（UTC）';

-- +goose Down
DROP TABLE platform_idempotency_key;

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
