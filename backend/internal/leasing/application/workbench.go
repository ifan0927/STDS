package application

import (
	"context"
	"strings"
	"time"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type LeaseStore interface {
	LockLeaseForRenewal(ctx context.Context, leaseID string) error
	SaveRenewal(ctx context.Context, in RenewalInput, preview LeasePreview, actorID string, at time.Time) error
	LeaseRentSchedule(context.Context, string) (RentSchedule, error)
	LockLeaseForRentAdjustment(ctx context.Context, leaseID string) error
	SaveRentAdjustment(ctx context.Context, in RentAdjustmentInput, preview LeasePreview, actorID string, at time.Time) error
	LeaseByID(context.Context, string) (LeaseDetails, error)
	LeasePeriodOverlaps(context.Context, string, time.Time, time.Time) (bool, error)
	InsertLease(context.Context, Lease) (string, error)
	LockLeaseForVoid(ctx context.Context, leaseID string) (hasRentReceipts bool, err error)
	VoidLeaseAndDepositReceipts(ctx context.Context, void LeaseVoid, actorID string) (voidedByName string, err error)
	InsertDepositReceipt(ctx context.Context, lease Lease, handlerID string, recordedAt time.Time) (id, handlerName string, err error)
	LockLeaseAndReadCharge(ctx context.Context, leaseID, chargeID string) (originalAmount, amountDue int, hasReceipts bool, err error)
	InsertChargeAdjustment(ctx context.Context, charge AdjustedCharge, previousAmount int, actorID string) (adjustedByName string, err error)
	LockLeaseAndReadOutstanding(ctx context.Context, leaseID string) (map[string]int, error)
	RecordedReceiptAmounts(ctx context.Context, leaseID string, date time.Time, method string) (map[int]bool, error)
	InsertReceipt(ctx context.Context, receipt Receipt, handlerID string, recordedAt time.Time) (string, error)
	LockLeaseAndReadReceipt(ctx context.Context, leaseID, receiptID string) (receipt Receipt, voided bool, err error)
	InsertReceiptVoid(ctx context.Context, receipt VoidedReceipt, actorID string) (voidedByName string, err error)
	ListWorkbenchRows(context.Context, WorkbenchFilter, time.Time) (WorkbenchPage, error)
}

type WorkbenchFilter struct {
	PropertyID, RoomID, View, Query string
	PhoneDigits                     string
	Page, PageSize                  int
}

func workbenchPhoneDigits(query string) string {
	digits := strings.NewReplacer("-", "", "#", "", " ", "").Replace(query)
	if len(digits) < 4 || strings.ContainsFunc(digits, func(r rune) bool { return r < '0' || r > '9' }) {
		return ""
	}
	return digits
}

type WorkbenchPage struct {
	Items []WorkbenchRow
	Total int
}

type WorkbenchRow struct {
	ID, Number, PropertyID, PropertyDisplayName string
	Status                                      domain.RoomStatus
	Lease                                       *WorkbenchLease
	Due                                         *WorkbenchDue
}

type WorkbenchDue struct {
	RentOutstanding, DepositOutstanding int
	EarliestDueDate                     time.Time
	OverdueDays                         int
}

type WorkbenchLease struct {
	ID, TenantName     string
	StartDate, EndDate time.Time
	Status             domain.LeaseStatus
	DaysToEnd          int
	HasNext            bool
}

type leaseCases struct {
	tenantDetails partyCases
	store         LeaseStore
	properties    PropertyStore
	rooms         RoomStore
	parties       PartyStore
}

func (l leaseCases) listWorkbenchRows(ctx context.Context, c usecase.Call, f WorkbenchFilter) (WorkbenchPage, error) {
	if f.View != "all" && f.View != "expiring" && f.View != "vacant" && f.View != "due" {
		return WorkbenchPage{}, platform.AtField(platform.ErrInvalidRequest, "view")
	}
	if platform.HasControlCharacter(f.Query) {
		return WorkbenchPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
	}
	f.PhoneDigits = workbenchPhoneDigits(f.Query)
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
