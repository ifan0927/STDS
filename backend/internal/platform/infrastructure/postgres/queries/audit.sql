-- name: WriteAuditEntry :exec
INSERT INTO platform_audit_log (occurred_at, actor_id, action, target_type, target_id)
VALUES (@occurred_at, @actor_id, @action, @target_type, @target_id);
