package application

import (
	"context"
	"time"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type LeaseStore interface {
	ListWorkbenchRows(context.Context, WorkbenchFilter, time.Time) (WorkbenchPage, error)
}

type WorkbenchFilter struct {
	PropertyID, View string
	Page, PageSize   int
}

type WorkbenchPage struct {
	Items []WorkbenchRow
	Total int
}

type WorkbenchRow struct {
	ID, Number, PropertyID, PropertyDisplayName string
	Status                                      domain.RoomStatus
	Lease                                       *WorkbenchLease
}

type WorkbenchLease struct {
	ID, TenantName     string
	StartDate, EndDate time.Time
	Status             domain.LeaseStatus
	DaysToEnd          int
	HasNext            bool
}

type leaseCases struct {
	store LeaseStore
}

func (l leaseCases) listWorkbenchRows(ctx context.Context, c usecase.Call, f WorkbenchFilter) (WorkbenchPage, error) {
	if f.View != "all" && f.View != "expiring" && f.View != "vacant" {
		return WorkbenchPage{}, platform.AtField(platform.ErrInvalidRequest, "view")
	}
	today := domain.TaipeiDate(c.Now)
	page, err := l.store.ListWorkbenchRows(ctx, f, midnightUTC(today))
	if err != nil {
		return WorkbenchPage{}, err
	}
	for _, row := range page.Items {
		if lease := row.Lease; lease != nil {
			lease.Status, lease.DaysToEnd = domain.LeaseState(today, calendarDate(lease.StartDate), calendarDate(lease.EndDate))
		}
	}
	return page, nil
}
