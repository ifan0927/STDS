package application

import (
	"context"
	"math"
	"time"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type NewLease struct {
	RoomID, TenantID               string
	StartDate, EndDate             time.Time
	Cycle                          string
	MonthlyRent, BillingHalfMonths int
	DepositAmount                  int
	// Preserve the idempotency hash of requests made before receipts were supported.
	DepositReceipt *NewDepositReceipt `json:",omitempty"`
}

type NewDepositReceipt struct {
	Method       string
	ReceivedDate time.Time
}

type Lease struct {
	ID string
	NewLease
	RentCharges                          []RentPeriod
	DepositDueDate                       time.Time
	ChargeDeposit                        bool
	DepositReceiptID, DepositHandlerName string
	DepositReceivedAmount                int
}

// The room and its property can disappear between the initial lookup and the locks.
func leaseRoomLookupError(err error) error {
	errs := platform.AsErrors(err)
	if len(errs) == 1 && (errs[0].Code == domain.ErrRoomNotFound || errs[0].Code == domain.ErrPropertyNotFound) {
		return platform.AtField(domain.ErrLeaseRoomUnknown, "roomId")
	}
	return err
}

func (l leaseCases) createLease(ctx context.Context, c usecase.Call, in NewLease) (Lease, error) {
	// Only the immutable property ID is safe to read before locking.
	propertyID, err := l.rooms.RoomPropertyID(ctx, in.RoomID)
	if err != nil {
		return Lease{}, leaseRoomLookupError(err)
	}
	status, err := l.properties.LockPropertyStatusByID(ctx, propertyID)
	if err != nil {
		return Lease{}, leaseRoomLookupError(err)
	}
	room, err := l.rooms.LockRoomByID(ctx, in.RoomID)
	if err != nil {
		return Lease{}, leaseRoomLookupError(err)
	}
	if err := domain.ValidateLeaseRoom(status, room.Status); err != nil {
		return Lease{}, err
	}
	prices, err := l.rooms.RoomRentsByID(ctx, in.RoomID)
	if err != nil {
		return Lease{}, err
	}

	var errs platform.Errors
	if tenant, err := l.parties.LockPartyByID(ctx, in.TenantID); err != nil {
		if cause := platform.AsErrors(err); len(cause) != 1 || cause[0].Code != domain.ErrPartyNotFound {
			return Lease{}, err
		}
		errs = append(errs, platform.AtField(domain.ErrLeaseTenantUnknown, "tenantId"))
	} else {
		errs = append(errs, domain.ValidateLeaseTenant(tenant.Phones, tenant.IdentityType)...)
	}

	rent := domain.RoomRent{
		Cycle: domain.RentCycle(in.Cycle), MonthlyRent: in.MonthlyRent, BillingHalfMonths: in.BillingHalfMonths,
	}
	start := calendarDate(in.StartDate)
	periods, err := domain.LeaseRentPeriods(start, calendarDate(in.EndDate), rent, prices)
	if err != nil {
		fields := platform.AsErrors(err)
		if len(fields) == 0 {
			return Lease{}, err
		}
		errs = append(errs, fields...)
	}
	if in.DepositAmount < 0 || in.DepositAmount > math.MaxInt32 {
		errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "deposit.amount"))
	}
	if receipt := in.DepositReceipt; receipt != nil {
		errs = append(errs, domain.ValidateDepositReceipt(in.DepositAmount, calendarDate(receipt.ReceivedDate), domain.TaipeiDate(c.Now))...)
	}
	// PostgreSQL cannot construct a reversed range. The domain reports that date error.
	if !in.EndDate.Before(in.StartDate) {
		overlap, err := l.store.LeasePeriodOverlaps(ctx, in.RoomID, in.StartDate, in.EndDate)
		if err != nil {
			return Lease{}, err
		}
		if overlap {
			errs = append(errs, platform.AtField(domain.ErrLeasePeriodOverlap, "startDate"))
		}
	}
	if len(errs) > 0 {
		return Lease{}, errs
	}

	deposit, charge := domain.LeaseDeposit(start, in.DepositAmount)
	lease := Lease{
		NewLease: in, RentCharges: rentPeriods(periods),
		DepositDueDate: midnightUTC(deposit.DueDate), ChargeDeposit: charge,
	}
	lease.ID, err = l.store.InsertLease(ctx, lease)
	if err != nil {
		return Lease{}, err
	}
	if in.DepositReceipt != nil {
		lease.DepositReceiptID, lease.DepositHandlerName, err = l.store.InsertDepositReceipt(ctx, lease, c.Actor.UserID, c.Now)
		if err != nil {
			return Lease{}, err
		}
		lease.DepositReceivedAmount = deposit.Amount
	}
	return lease, nil
}

type DepositReceipt struct {
	ID, HandlerName, Method string
	ReceivedDate            time.Time
	Amount                  int
}

type LeaseDetails struct {
	DepositReceipts []DepositReceipt
	Lease
	RoomNumber, PropertyID, PropertyDisplayName string
	Tenant                                      Party
	Status                                      domain.LeaseStatus
	DaysToEnd, AmountDue, RentTotalAmount       int
}

func (l leaseCases) viewLease(ctx context.Context, c usecase.Call, id string) (LeaseDetails, error) {
	lease, err := l.store.LeaseByID(ctx, id)
	if err != nil {
		return LeaseDetails{}, err
	}
	lease.Tenant, err = l.tenantDetails.describeStoredParty(c.Actor, lease.Tenant)
	if err != nil {
		return LeaseDetails{}, err
	}
	lease.Status, lease.DaysToEnd = domain.LeaseState(domain.TaipeiDate(c.Now), calendarDate(lease.StartDate), calendarDate(lease.EndDate))
	lease.AmountDue, err = domain.AmountDue(lease.MonthlyRent, lease.BillingHalfMonths)
	if err != nil {
		return LeaseDetails{}, err
	}
	for _, receipt := range lease.DepositReceipts {
		lease.DepositReceivedAmount += receipt.Amount
	}
	for _, charge := range lease.RentCharges {
		lease.RentTotalAmount += charge.AmountDue
	}
	return lease, nil
}
