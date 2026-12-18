-- +goose Up
CREATE TABLE platform_email_outbox (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind       text        NOT NULL CHECK (kind IN ('user_first_login')),
    user_id    uuid        NOT NULL REFERENCES platform_user (id),
    created_at timestamptz NOT NULL,
    sent_at    timestamptz,
    CHECK (sent_at IS NULL OR sent_at >= created_at)
);

COMMENT ON TABLE  platform_email_outbox            IS '待寄送的 email 通知，每個事件一列，與事件在同一個交易寫入。目前還沒有寄送程式，資料只會累積、不會寄出；日後的寄送程式讀取尚未寄出的列，寄出後填入 sent_at。收件人在寄送時才決定（當時仍有效的管理員），因此不存收件人。這不是業務資料，沒有 source_system／legacy_id';
COMMENT ON COLUMN platform_email_outbox.id         IS '流水號，由資料庫產生，依寫入順序遞增';
COMMENT ON COLUMN platform_email_outbox.kind       IS '通知種類：user_first_login 為管理員預先建立的人員第一次登入，通知管理員';
COMMENT ON COLUMN platform_email_outbox.user_id    IS '通知所說的人員';
COMMENT ON COLUMN platform_email_outbox.created_at IS '事件發生時間（UTC）';
COMMENT ON COLUMN platform_email_outbox.sent_at    IS '寄出時間（UTC）；NULL 表示尚未寄出';

-- Sent rows are kept, so the sender finds the unsent ones through this
-- index instead of scanning the whole history.
CREATE INDEX platform_email_outbox_unsent_idx ON platform_email_outbox (id) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE platform_email_outbox;
