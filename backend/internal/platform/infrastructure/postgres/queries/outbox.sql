-- name: QueueEmail :exec
-- Queues one email notification. Its recipients are decided when it is
-- sent, so none are stored.
INSERT INTO platform_email_outbox (kind, user_id, created_at)
VALUES (@kind, @user_id, @created_at);
