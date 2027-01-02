package server_test

import (
	"context"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func (sampleLeases) LeaseRentSchedule(_ context.Context, id string) (application.RentSchedule, error) {
	if id != activeID {
		return application.RentSchedule{}, platform.New(domain.ErrLeaseNotFound)
	}
	start := domain.Date{Year: 2026, Month: 1, Day: 1}
	return application.RentSchedule{
		Terms: domain.RoomRent{Cycle: domain.Monthly, MonthlyRent: 5800, BillingHalfMonths: 2},
		Charges: []domain.RentCharge{{
			ChargeID: pendingID, MonthlyRent: 5800, OriginalAmount: 5800,
			Cycle: domain.Monthly, BillingHalfMonths: 2, FullPeriodStartDate: start,
			RentPeriod: domain.RentPeriod{
				StartDate: start, DueDate: start, EndDate: domain.Date{Year: 2026, Month: 1, Day: 31}, AmountDue: 5800,
			},
		}},
	}, nil
}
