package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/leasing/infrastructure/postgres/queries"
	"stds/backend/internal/platform/infrastructure/postgres"
)

type LeaseStore struct {
	Pool *pgxpool.Pool
}

func (s LeaseStore) ListWorkbenchRows(ctx context.Context, f application.WorkbenchFilter, today time.Time) (application.WorkbenchPage, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	params := queries.ListWorkbenchRowsParams{
		RoomID: f.RoomID, Query: f.Query, Phone: f.PhoneDigits,
		PropertyID: f.PropertyID, Mode: f.View, Today: pgtype.Date{Time: today, Valid: true},
		PageSize: int64(f.PageSize), RowOffset: int64(f.Page-1) * int64(f.PageSize),
	}
	rows, err := q.ListWorkbenchRows(ctx, params)
	if err != nil {
		return application.WorkbenchPage{}, fmt.Errorf("postgres: list workbench rows: %w", err)
	}
	page := application.WorkbenchPage{Items: make([]application.WorkbenchRow, len(rows))}
	if len(rows) > 0 {
		page.Total = int(rows[0].Total)
	} else if params.RowOffset > 0 {
		// An empty page has no window count. Read just the first row for its total.
		params.RowOffset, params.PageSize = 0, 1
		first, err := q.ListWorkbenchRows(ctx, params)
		if err != nil {
			return application.WorkbenchPage{}, fmt.Errorf("postgres: count workbench rows: %w", err)
		}
		if len(first) > 0 {
			page.Total = int(first[0].Total)
		}
	}
	for i, row := range rows {
		status := domain.RoomStatus(row.Status)
		if !status.Known() {
			return application.WorkbenchPage{}, errors.New("postgres: unknown room status")
		}
		page.Items[i] = application.WorkbenchRow{
			ID: row.ID, Number: row.Number, Status: status,
			PropertyID: row.PropertyID, PropertyDisplayName: row.PropertyDisplayName,
		}
		if row.EarliestDueDate.Valid {
			page.Items[i].Due = &application.WorkbenchDue{
				RentOutstanding: int(row.RentOutstanding), DepositOutstanding: int(row.DepositOutstanding),
				EarliestDueDate: row.EarliestDueDate.Time, OverdueDays: int(row.OverdueDays),
			}
		}
		if row.LeaseID != "" {
			page.Items[i].Lease = &application.WorkbenchLease{
				ID: row.LeaseID, TenantName: row.TenantName, StartDate: row.StartDate.Time, EndDate: row.EndDate.Time, HasNext: row.HasNext,
			}
		}
	}
	return page, nil
}
