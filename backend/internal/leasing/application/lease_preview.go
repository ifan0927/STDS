package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type RentAdjustmentInput struct {
	LeaseID, FromChargeID string
	MonthlyRent           int
}

type RenewalInput struct {
	LeaseID     string
	EndDate     time.Time
	MonthlyRent int
}

type RentSchedule struct {
	Terms                                 domain.RoomRent
	Charges                               []domain.RentCharge
	Voided, PropertyEnded                 bool
	NextStart                             time.Time
	Receipts, Voids, Adjustments, Changes int64
}

type LeasePreview struct {
	ReplacedIDs, KeptAdjustedIDs []string
	NewPeriods                   []PreviewPeriod
	WithReceipts, TotalAmount    int
	PreviewToken                 string
}

type PreviewPeriod struct {
	RentPeriod
	FullPeriodStartDate time.Time
	MonthlyRent         int
	Supplement, Merged  bool
}

func (l leaseCases) previewSchedule(ctx context.Context, id string) (RentSchedule, error) {
	s, err := l.store.LeaseRentSchedule(ctx, id)
	if err != nil {
		return RentSchedule{}, err
	}
	if s.Voided {
		return RentSchedule{}, platform.New(domain.ErrLeaseAlreadyVoided)
	}
	return s, nil
}

func (l leaseCases) previewRentAdjustment(ctx context.Context, _ usecase.Call, in RentAdjustmentInput) (LeasePreview, error) {
	return l.calculateRentAdjustment(ctx, in)
}

func (l leaseCases) calculateRentAdjustment(ctx context.Context, in RentAdjustmentInput) (LeasePreview, error) {
	s, err := l.previewSchedule(ctx, in.LeaseID)
	if err != nil {
		return LeasePreview{}, err
	}
	change, err := domain.AdjustRent(s.Charges, s.Terms, in.FromChargeID, in.MonthlyRent)
	if err != nil {
		return LeasePreview{}, err
	}
	return s.preview(in, change, false)
}

func (l leaseCases) previewRenewal(ctx context.Context, _ usecase.Call, in RenewalInput) (LeasePreview, error) {
	return l.calculateRenewal(ctx, in)
}

func (l leaseCases) calculateRenewal(ctx context.Context, in RenewalInput) (LeasePreview, error) {
	s, err := l.previewSchedule(ctx, in.LeaseID)
	if err != nil {
		return LeasePreview{}, err
	}
	if s.PropertyEnded {
		return LeasePreview{}, platform.New(domain.ErrRenewalPropertyEnded)
	}
	change, err := domain.RenewRent(s.Charges, s.Terms, calendarDate(in.EndDate), in.MonthlyRent)
	if fields := platform.AsErrors(err); len(fields) > 0 {
		return LeasePreview{}, fields[0]
	}
	if err != nil {
		return LeasePreview{}, err
	}
	if !s.NextStart.IsZero() && !in.EndDate.Before(s.NextStart) {
		return LeasePreview{}, platform.AtField(domain.ErrLeasePeriodOverlap, "endDate")
	}
	return s.preview(in, change, true)
}

func (s RentSchedule) preview(input any, change domain.RentChange, renewal bool) (LeasePreview, error) {
	// Include append-only event counts so reversing a payment or discount
	// cannot revive an earlier preview even when all amounts match again.
	data, err := json.Marshal([]any{input, s, change})
	if err != nil {
		return LeasePreview{}, err
	}
	token := sha256.Sum256(data)
	out := LeasePreview{
		ReplacedIDs: change.ReplacedIDs, KeptAdjustedIDs: change.KeptAdjustedIDs,
		WithReceipts: change.WithReceipts, TotalAmount: change.TotalAmount(s.Charges),
		PreviewToken: hex.EncodeToString(token[:]),
	}
	for i, c := range change.New {
		fullStart := c.StartDate
		if c.Supplement {
			// A supplement extends the last billing period, even after multiple splits.
			for j := len(s.Charges) - 1; j >= 0; j-- {
				if !s.Charges[j].Supplement {
					fullStart = s.Charges[j].StartDate
					break
				}
			}
		}
		out.NewPeriods = append(out.NewPeriods, PreviewPeriod{
			FullPeriodStartDate: midnightUTC(fullStart),
			RentPeriod: RentPeriod{StartDate: midnightUTC(c.StartDate), EndDate: midnightUTC(c.EndDate),
				DueDate: midnightUTC(c.DueDate), AmountDue: c.AmountDue, Partial: c.Partial},
			MonthlyRent: c.MonthlyRent, Supplement: c.Supplement,
			Merged: renewal && i == 0 && len(change.ReplacedIDs) > 0 && !c.Supplement && !c.Partial,
		})
	}
	return out, nil
}
