package application

import (
	"context"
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
}

type Lease struct {
	ID string
	NewLease
	RentCharges []RentPeriod
}

func (l leaseCases) createLease(ctx context.Context, _ usecase.Call, in NewLease) (Lease, error) {
	if _, err := l.rooms.LockRoomByID(ctx, in.RoomID); err != nil {
		if errs := platform.AsErrors(err); len(errs) == 1 && errs[0].Code == domain.ErrRoomNotFound {
			return Lease{}, platform.AtField(domain.ErrLeaseRoomUnknown, "roomId")
		}
		return Lease{}, err
	}
	prices, err := l.rooms.RoomRentsByID(ctx, in.RoomID)
	if err != nil {
		return Lease{}, err
	}

	var errs platform.Errors
	if _, err := l.parties.LockPartyByID(ctx, in.TenantID); err != nil {
		if cause := platform.AsErrors(err); len(cause) != 1 || cause[0].Code != domain.ErrPartyNotFound {
			return Lease{}, err
		}
		errs = append(errs, platform.AtField(domain.ErrLeaseTenantUnknown, "tenantId"))
	}

	rent := domain.RoomRent{
		Cycle: domain.RentCycle(in.Cycle), MonthlyRent: in.MonthlyRent, BillingHalfMonths: in.BillingHalfMonths,
	}
	periods, err := domain.LeaseRentPeriods(calendarDate(in.StartDate), calendarDate(in.EndDate), rent, prices)
	if err != nil {
		fields := platform.AsErrors(err)
		if len(fields) == 0 {
			return Lease{}, err
		}
		errs = append(errs, fields...)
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

	lease := Lease{NewLease: in, RentCharges: rentPeriods(periods)}
	lease.ID, err = l.store.InsertLease(ctx, lease)
	if err != nil {
		return Lease{}, err
	}
	return lease, nil
}
