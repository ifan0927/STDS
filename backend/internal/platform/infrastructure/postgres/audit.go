package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application/usecase"
)

// AuditWriter implements usecase.AuditWriter on platform_audit_log.
type AuditWriter struct {
	Pool *pgxpool.Pool
}

// Write inserts e using the transaction in ctx.
func (w AuditWriter) Write(ctx context.Context, e usecase.AuditEntry) error {
	_, err := Conn(ctx, w.Pool).Exec(ctx, `
		INSERT INTO platform_audit_log (occurred_at, actor_id, action, target_type, target_id)
		VALUES ($1, $2, $3, $4, $5)`,
		e.OccurredAt, e.ActorID, string(e.Action), e.TargetType, e.TargetID)
	if err != nil {
		return fmt.Errorf("postgres: write audit entry: %w", err)
	}
	return nil
}
