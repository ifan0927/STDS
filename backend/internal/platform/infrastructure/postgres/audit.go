package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres/queries"
)

// AuditWriter implements usecase.AuditWriter on platform_audit_log.
type AuditWriter struct {
	Pool *pgxpool.Pool
}

// Write inserts e using the transaction in ctx.
func (w AuditWriter) Write(ctx context.Context, e usecase.AuditEntry) error {
	err := queries.New(Conn(ctx, w.Pool)).WriteAuditEntry(ctx, queries.WriteAuditEntryParams{
		OccurredAt: e.OccurredAt, ActorID: e.ActorID, Action: string(e.Action),
		TargetType: e.TargetType, TargetID: e.TargetID,
	})
	if err != nil {
		return fmt.Errorf("postgres: write audit entry: %w", err)
	}
	return nil
}
