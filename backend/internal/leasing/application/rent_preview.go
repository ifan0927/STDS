package application

import (
	"context"
	"time"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
)

type RentPreviewInput struct {
	RoomID             string
	StartDate, EndDate time.Time
	Cycle              string
	MonthlyRent        int
}

type RentPreview struct {
	BillingHalfMonths int
	Periods           []RentPeriod
	TotalAmount       int
}

type RentPeriod struct {
	StartDate, EndDate, DueDate time.Time
	AmountDue                   int
	Partial                     bool
}

func (r roomCases) previewRentPeriods(ctx context.Context, _ usecase.Call, in RentPreviewInput) (RentPreview, error) {
	prices, err := r.store.RoomRentsByID(ctx, in.RoomID)
	if err != nil {
		return RentPreview{}, err
	}
	preview, err := domain.PreviewRentPeriods(calendarDate(in.StartDate), calendarDate(in.EndDate),
		domain.RentCycle(in.Cycle), in.MonthlyRent, prices)
	if err != nil {
		return RentPreview{}, err
	}
	return RentPreview{
		BillingHalfMonths: preview.BillingHalfMonths, TotalAmount: preview.TotalAmount,
		Periods: rentPeriods(preview.Periods),
	}, nil
}

func rentPeriods(periods []domain.RentPeriod) []RentPeriod {
	out := make([]RentPeriod, len(periods))
	for i, p := range periods {
		out[i] = RentPeriod{
			StartDate: midnightUTC(p.StartDate), EndDate: midnightUTC(p.EndDate), DueDate: midnightUTC(p.DueDate),
			AmountDue: p.AmountDue, Partial: p.Partial,
		}
	}
	return out
}

func calendarDate(t time.Time) domain.Date {
	y, m, d := t.Date()
	return domain.Date{Year: y, Month: m, Day: d}
}

func midnightUTC(d domain.Date) time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}
