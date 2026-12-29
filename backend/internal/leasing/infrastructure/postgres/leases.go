package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/leasing/infrastructure/postgres/queries"
	platform "stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres"
)

func leaseDate(d time.Time) pgtype.Date {
	return pgtype.Date{Time: d, Valid: true}
}

func (s LeaseStore) LeasePeriodOverlaps(ctx context.Context, roomID string, start, end time.Time) (bool, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	overlap, err := q.LeasePeriodOverlaps(ctx, queries.LeasePeriodOverlapsParams{
		RoomID: roomID, StartDate: leaseDate(start), EndDate: leaseDate(end),
	})
	if err != nil {
		return false, fmt.Errorf("postgres: check lease period: %w", err)
	}
	return overlap, nil
}

func (s LeaseStore) InsertLease(ctx context.Context, lease application.Lease) (string, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return "", errors.New("postgres: lease write outside a transaction")
	}
	q := queries.New(tx)
	id, err := q.InsertLease(ctx, queries.InsertLeaseParams{
		RoomID: lease.RoomID, TenantID: lease.TenantID, Cycle: lease.Cycle,
		StartDate: leaseDate(lease.StartDate), EndDate: leaseDate(lease.EndDate),
		MonthlyRent: int64(lease.MonthlyRent), BillingHalfMonths: int64(lease.BillingHalfMonths),
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23P01" && pgErr.ConstraintName == "leasing_lease_room_period_excl" {
			return "", platform.AtField(domain.ErrLeasePeriodOverlap, "startDate")
		}
		return "", fmt.Errorf("postgres: insert lease: %w", err)
	}

	charges := queries.InsertRentChargesParams{LeaseID: id}
	for _, charge := range lease.RentCharges {
		charges.Starts = append(charges.Starts, leaseDate(charge.StartDate))
		charges.Ends = append(charges.Ends, leaseDate(charge.EndDate))
		charges.DueDates = append(charges.DueDates, leaseDate(charge.DueDate))
		charges.Amounts = append(charges.Amounts, int64(charge.AmountDue))
	}
	if err := q.InsertRentCharges(ctx, charges); err != nil {
		return "", fmt.Errorf("postgres: insert rent charges: %w", err)
	}
	if lease.ChargeDeposit {
		if err := q.InsertDepositCharge(ctx, queries.InsertDepositChargeParams{
			LeaseID: id, DueDate: leaseDate(lease.DepositDueDate), Amount: int64(lease.DepositAmount),
		}); err != nil {
			return "", fmt.Errorf("postgres: insert deposit charge: %w", err)
		}
	}
	return id, nil
}

func (s LeaseStore) InsertDepositReceipt(ctx context.Context, lease application.Lease, handlerID string, recordedAt time.Time) (string, string, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return "", "", errors.New("postgres: deposit receipt write outside a transaction")
	}
	receipt := lease.DepositReceipt
	row, err := queries.New(tx).InsertDepositReceipt(ctx, queries.InsertDepositReceiptParams{
		LeaseID: lease.ID, Method: receipt.Method, ReceivedDate: leaseDate(receipt.ReceivedDate),
		HandledBy: handlerID, RecordedAt: pgtype.Timestamptz{Time: recordedAt, Valid: true},
	})
	if err != nil {
		return "", "", fmt.Errorf("postgres: insert deposit receipt: %w", err)
	}
	return row.ID, row.HandlerName, nil
}
