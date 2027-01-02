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

	charges := make([]application.PreviewPeriod, len(lease.RentCharges))
	for i, period := range lease.RentCharges {
		charges[i] = application.PreviewPeriod{
			RentPeriod: period, FullPeriodStartDate: period.StartDate,
			Cycle: lease.Cycle, MonthlyRent: lease.MonthlyRent, BillingHalfMonths: lease.BillingHalfMonths,
		}
	}
	if err := insertRentCharges(ctx, q, id, charges); err != nil {
		return "", err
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

func insertRentCharges(ctx context.Context, q *queries.Queries, id string, periods []application.PreviewPeriod) error {
	charges := queries.InsertRentChargesParams{LeaseID: id}
	for _, charge := range periods {
		charges.Cycles = append(charges.Cycles, charge.Cycle)
		charges.BillingHalfMonths = append(charges.BillingHalfMonths, int64(charge.BillingHalfMonths))
		charges.MonthlyRents = append(charges.MonthlyRents, int64(charge.MonthlyRent))
		charges.FullStarts = append(charges.FullStarts, leaseDate(charge.FullPeriodStartDate))
		charges.Starts = append(charges.Starts, leaseDate(charge.StartDate))
		charges.Ends = append(charges.Ends, leaseDate(charge.EndDate))
		charges.DueDates = append(charges.DueDates, leaseDate(charge.DueDate))
		charges.Amounts = append(charges.Amounts, int64(charge.AmountDue))
	}
	count, err := q.InsertRentCharges(ctx, charges)
	if err != nil {
		return fmt.Errorf("postgres: insert rent charges: %w", err)
	}
	if count != int64(len(periods)) {
		return fmt.Errorf("postgres: inserted %d of %d rent charges", count, len(periods))
	}
	return nil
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

func (s LeaseStore) LeaseByID(ctx context.Context, id string) (application.LeaseDetails, error) {
	q := queries.New(postgres.Conn(ctx, s.Pool))
	rows, err := q.LeaseDetails(ctx, id)
	if err != nil {
		return application.LeaseDetails{}, fmt.Errorf("postgres: read lease: %w", err)
	}
	if len(rows) == 0 {
		return application.LeaseDetails{}, platform.New(domain.ErrLeaseNotFound)
	}
	r := rows[0]
	lease := application.LeaseDetails{
		Voided: r.LeaseVoided, PropertyEnded: r.PropertyEnded,
		Lease: application.Lease{
			ID: r.ID, DepositDueDate: r.StartDate.Time,
			NewLease: application.NewLease{
				RoomID: r.RoomID, TenantID: r.TenantID, StartDate: r.StartDate.Time, EndDate: r.EndDate.Time,
				Cycle: r.Cycle, MonthlyRent: int(r.MonthlyRent), BillingHalfMonths: int(r.BillingHalfMonths),
			},
		},
		RoomNumber: r.Number, PropertyID: r.PropertyID, PropertyDisplayName: r.PropertyDisplayName,
		Tenant: application.Party{
			ID: r.TenantID, Name: r.TenantName, Category: domain.PartyCategory(r.Category), Phones: r.Phones,
			IdentityType: r.IdentityType.String, IdentityCiphertext: r.IdentityCiphertext,
		},
	}
	// The same snapshot supplies balances and history. Rows for each period are contiguous.
	for _, row := range rows {
		if row.ReceiptID != "" {
			lease.Receipts = append(lease.Receipts, application.LeaseReceipt{
				Kind: row.Kind, Cycle: row.ChargeCycle.String,
				StartDate: row.PeriodStartDate.Time, EndDate: row.PeriodEndDate.Time,
				VoidedReceipt: application.VoidedReceipt{
					Receipt: application.Receipt{
						ID: row.ReceiptID, ChargeID: row.ChargeID, HandlerName: row.HandlerName,
						Amount: int(row.ReceivedAmount), Method: row.Method, ReceivedDate: row.ReceivedDate.Time,
						IsSettlement: row.IsSettlement,
					},
					VoidedByName: row.VoidedByName, VoidedAt: row.VoidedAt.Time, Reason: row.Reason,
				},
				RecordedAt: row.RecordedAt.Time,
			})
			if row.Kind == "deposit" && !row.VoidedAt.Valid {
				lease.DepositReceipts = append(lease.DepositReceipts, application.DepositReceipt{
					ID: row.ReceiptID, HandlerName: row.HandlerName, Amount: int(row.ReceivedAmount),
					Method: row.Method, ReceivedDate: row.ReceivedDate.Time,
				})
			}
		}
		// Superseded charges contribute receipt history only.
		if !row.HasBalance {
			continue
		}
		if n := len(lease.Charges); n > 0 && lease.Charges[n-1].ID == row.ChargeID {
			continue
		}
		period := application.RentPeriod{
			StartDate: row.PeriodStartDate.Time, EndDate: row.PeriodEndDate.Time,
			DueDate: row.DueDate.Time, AmountDue: int(row.Amount),
		}
		lease.Charges = append(lease.Charges, application.LeaseCharge{
			Cycle: row.ChargeCycle.String, MonthlyRent: int(row.ChargeMonthlyRent.Int32), Supplement: row.Supplement,
			BillingHalfMonths: int(row.ChargeHalfMonths.Int32),
			ID:                row.ChargeID, Kind: row.Kind, RentPeriod: period, OriginalAmount: int(row.OriginalAmount),
			ReceivedAmount: int(row.Paid), OutstandingAmount: int(row.Outstanding), Settled: row.Settled,
			AdjustedAt: row.AdjustedAt.Time, AdjustedByName: row.AdjustedByName,
		})
		switch row.Kind {
		case "rent":
			lease.RentCharges = append(lease.RentCharges, period)
		case "deposit":
			lease.DepositAmount, lease.DepositDueDate = int(row.Amount), row.DueDate.Time
			lease.DepositReceivedAmount = int(row.Paid)
		}
	}
	changes, err := q.LeaseChanges(ctx, id)
	if err != nil {
		return application.LeaseDetails{}, fmt.Errorf("postgres: read lease changes: %w", err)
	}
	for _, change := range changes {
		lease.Changes = append(lease.Changes, application.LeaseChange{
			Kind: change.Kind, ChangedAt: change.ChangedAt.Time, ChangedByName: change.DisplayName,
			PreviousEndDate: change.PreviousEndDate.Time, NewEndDate: change.NewEndDate.Time,
			EffectiveStart:      change.EffectivePeriodStartDate.Time,
			PreviousMonthlyRent: int(change.PreviousMonthlyRent), NewMonthlyRent: int(change.NewMonthlyRent),
		})
	}
	others, err := q.OtherLeases(ctx, queries.OtherLeasesParams{RoomID: r.RoomID, ID: r.ID})
	if err != nil {
		return application.LeaseDetails{}, fmt.Errorf("postgres: read other leases: %w", err)
	}
	for _, other := range others {
		lease.OtherLeases = append(lease.OtherLeases, application.OtherLease{
			ID: other.ID, TenantName: other.TenantName,
			StartDate: other.StartDate.Time, EndDate: other.EndDate.Time,
		})
	}
	return lease, nil
}

// Check the locked row before looking up a charge or receipt. Each operation
// retains its own not-found response when the lease does not exist.
func lockLeaseForCollection(ctx context.Context, q *queries.Queries, id string, missing platform.Code) error {
	voided, err := q.LockLease(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return platform.New(missing)
	}
	if err != nil {
		return fmt.Errorf("postgres: lock lease: %w", err)
	}
	if voided {
		return platform.New(domain.ErrLeaseAlreadyVoided)
	}
	return nil
}

func (s LeaseStore) LockLeaseForVoid(ctx context.Context, leaseID string) (bool, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return false, errors.New("postgres: lease lock outside a transaction")
	}
	q := queries.New(tx)
	if err := lockLeaseForCollection(ctx, q, leaseID, domain.ErrLeaseNotFound); err != nil {
		return false, err
	}
	hasRentReceipts, err := q.HasRentReceipts(ctx, leaseID)
	if err != nil {
		return false, fmt.Errorf("postgres: check rent receipts: %w", err)
	}
	return hasRentReceipts, nil
}

func (s LeaseStore) VoidLeaseAndDepositReceipts(ctx context.Context, void application.LeaseVoid, actorID string) (string, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return "", errors.New("postgres: lease void outside a transaction")
	}
	name, err := queries.New(tx).VoidLeaseAndDepositReceipts(ctx, queries.VoidLeaseAndDepositReceiptsParams{
		LeaseID: void.LeaseID, ActorID: actorID, Reason: void.Reason,
		VoidTime: pgtype.Timestamptz{Time: void.VoidedAt, Valid: true},
	})
	if err != nil {
		return "", fmt.Errorf("postgres: void lease and deposit receipts: %w", err)
	}
	return name, nil
}

func (s LeaseStore) LockLeaseAndReadReceipt(ctx context.Context, leaseID, receiptID string) (application.Receipt, bool, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return application.Receipt{}, false, errors.New("postgres: lease lock outside a transaction")
	}
	q := queries.New(tx)
	if err := lockLeaseForCollection(ctx, q, leaseID, domain.ErrReceiptNotFound); err != nil {
		return application.Receipt{}, false, err
	}
	r, err := q.ReceiptForVoid(ctx, queries.ReceiptForVoidParams{LeaseID: leaseID, ReceiptID: receiptID})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Receipt{}, false, platform.New(domain.ErrReceiptNotFound)
	}
	if err != nil {
		return application.Receipt{}, false, fmt.Errorf("postgres: read receipt: %w", err)
	}
	return application.Receipt{
		ID: r.ID, ChargeID: r.ChargeID, Amount: int(r.Amount), Method: r.Method,
		HandlerName: r.HandlerName, ReceivedDate: r.ReceivedDate.Time, IsSettlement: r.IsSettlement,
	}, r.Voided, nil
}

func (s LeaseStore) InsertReceiptVoid(ctx context.Context, receipt application.VoidedReceipt, actorID string) (string, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return "", errors.New("postgres: receipt void outside a transaction")
	}
	name, err := queries.New(tx).InsertReceiptVoid(ctx, queries.InsertReceiptVoidParams{
		ReceiptID: receipt.ID, ChargeID: receipt.ChargeID, Reason: receipt.Reason,
		VoidedBy: actorID, VoidedAt: pgtype.Timestamptz{Time: receipt.VoidedAt, Valid: true},
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "leasing_receipt_void_receipt_id_key" {
			return "", platform.New(domain.ErrReceiptAlreadyVoided)
		}
		return "", fmt.Errorf("postgres: insert receipt void: %w", err)
	}
	return name, nil
}

func (s LeaseStore) LockLeaseAndReadCharge(ctx context.Context, leaseID, chargeID string) (originalAmount, amountDue int, hasReceipts bool, err error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return 0, 0, false, errors.New("postgres: lease lock outside a transaction")
	}
	q := queries.New(tx)
	if err := lockLeaseForCollection(ctx, q, leaseID, domain.ErrChargeNotFound); err != nil {
		return 0, 0, false, err
	}
	row, err := q.ChargeForAdjustment(ctx, queries.ChargeForAdjustmentParams{LeaseID: leaseID, ChargeID: chargeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, false, platform.New(domain.ErrChargeNotFound)
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("postgres: read charge: %w", err)
	}
	return int(row.OriginalAmount), int(row.AmountDue), row.HasReceipts, nil
}

func (s LeaseStore) InsertChargeAdjustment(ctx context.Context, charge application.AdjustedCharge, previousAmount int, actorID string) (string, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return "", errors.New("postgres: charge adjustment outside a transaction")
	}
	name, err := queries.New(tx).InsertChargeAdjustment(ctx, queries.InsertChargeAdjustmentParams{
		ChargeID: charge.ChargeID, PreviousAmount: int64(previousAmount), NewAmount: int64(charge.AmountDue),
		AdjustedBy: actorID, AdjustedAt: pgtype.Timestamptz{Time: charge.AdjustedAt, Valid: true},
	})
	if err != nil {
		return "", fmt.Errorf("postgres: insert charge adjustment: %w", err)
	}
	return name, nil
}

func (s LeaseStore) LockLeaseAndReadOutstanding(ctx context.Context, leaseID string) (map[string]int, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return nil, errors.New("postgres: lease lock outside a transaction")
	}
	q := queries.New(tx)
	if err := lockLeaseForCollection(ctx, q, leaseID, domain.ErrLeaseNotFound); err != nil {
		return nil, err
	}
	rows, err := q.OutstandingForReceipts(ctx, leaseID)
	if err != nil {
		return nil, fmt.Errorf("postgres: read outstanding amounts: %w", err)
	}
	outstanding := make(map[string]int, len(rows))
	for _, row := range rows {
		outstanding[row.ID] = int(row.Outstanding)
	}
	return outstanding, nil
}

func (s LeaseStore) RecordedReceiptAmounts(ctx context.Context, leaseID string, date time.Time, method string) (map[int]bool, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return nil, errors.New("postgres: duplicate receipt check outside a transaction")
	}
	amounts, err := queries.New(tx).RecordedReceiptAmounts(ctx, queries.RecordedReceiptAmountsParams{
		LeaseID: leaseID, ReceivedDate: leaseDate(date), Method: method,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: read recorded receipt amounts: %w", err)
	}
	recorded := make(map[int]bool, len(amounts))
	for _, amount := range amounts {
		recorded[int(amount)] = true
	}
	return recorded, nil
}

func (s LeaseStore) InsertReceipt(ctx context.Context, receipt application.Receipt, handlerID string, recordedAt time.Time) (string, error) {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return "", errors.New("postgres: receipt write outside a transaction")
	}
	id, err := queries.New(tx).InsertReceipt(ctx, queries.InsertReceiptParams{
		ChargeID: receipt.ChargeID, Amount: int64(receipt.Amount), Method: receipt.Method,
		ReceivedDate: leaseDate(receipt.ReceivedDate), HandledBy: handlerID,
		IsSettlement: receipt.IsSettlement,
		RecordedAt:   pgtype.Timestamptz{Time: recordedAt, Valid: true},
	})
	if err != nil {
		return "", fmt.Errorf("postgres: insert receipt: %w", err)
	}
	return id, nil
}

func rentDate(date pgtype.Date) domain.Date {
	y, m, d := date.Time.Date()
	return domain.Date{Year: y, Month: m, Day: d}
}

func (s LeaseStore) LeaseRentSchedule(ctx context.Context, id string) (application.RentSchedule, error) {
	rows, err := queries.New(postgres.Conn(ctx, s.Pool)).LeaseRentSchedule(ctx, id)
	if err != nil {
		return application.RentSchedule{}, fmt.Errorf("postgres: read rent schedule: %w", err)
	}
	if len(rows) == 0 {
		return application.RentSchedule{}, platform.New(domain.ErrLeaseNotFound)
	}
	r := rows[0]
	schedule := application.RentSchedule{
		Terms:  domain.RoomRent{Cycle: domain.RentCycle(r.Cycle), MonthlyRent: int(r.MonthlyRent), BillingHalfMonths: int(r.BillingHalfMonths)},
		Voided: r.Voided, PropertyEnded: r.PropertyEnded, NextStart: r.NextStart.Time, Changes: r.Changes,
	}
	for _, row := range rows {
		// The token covers the entire lease, including deposits and past charges.
		schedule.Receipts += row.Receipts
		schedule.Voids += row.Voids
		schedule.Adjustments += row.Adjustments
		if !row.ActiveRent {
			continue
		}
		period := domain.RentPeriod{
			StartDate: rentDate(row.PeriodStartDate), EndDate: rentDate(row.PeriodEndDate),
			DueDate: rentDate(row.DueDate), AmountDue: int(row.AmountDue),
		}
		charge := domain.RentCharge{
			RentPeriod: period, ChargeID: row.ChargeID, MonthlyRent: int(row.ChargeRent.Int32),
			Cycle: domain.RentCycle(row.ChargeCycle.String), BillingHalfMonths: int(row.ChargeHalfMonths.Int32),
			FullPeriodStartDate: rentDate(row.FullPeriodStartDate),
			OriginalAmount:      int(row.OriginalAmount.Int64), Adjusted: row.Adjustments > 0, Supplement: row.Supplement,
			ReceiptCount: int(row.Receipts), VoidedCount: int(row.Voids),
		}
		charge.DerivePartial(rentDate(r.StartDate))
		schedule.Charges = append(schedule.Charges, charge)
	}
	return schedule, nil
}

func (s LeaseStore) LockLeaseForRentAdjustment(ctx context.Context, id string) error {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return errors.New("postgres: lease lock outside a transaction")
	}
	return lockLeaseForCollection(ctx, queries.New(tx), id, domain.ErrLeaseNotFound)
}

func (s LeaseStore) SaveRentAdjustment(ctx context.Context, in application.RentAdjustmentInput, preview application.LeasePreview, actorID string, at time.Time) error {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return errors.New("postgres: rent adjustment outside a transaction")
	}
	q := queries.New(tx)
	changeID, err := q.InsertRentChange(ctx, queries.InsertRentChangeParams{
		LeaseID: in.LeaseID, FromChargeID: in.FromChargeID, MonthlyRent: int64(in.MonthlyRent),
		ActorID: actorID, ChangedAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("postgres: record rent change: %w", err)
	}
	return applyLeaseChange(ctx, q, in.LeaseID, changeID, preview)
}

func (s LeaseStore) LockLeaseForRenewal(ctx context.Context, id string) error {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return errors.New("postgres: renewal lock outside a transaction")
	}
	q := queries.New(tx)
	// Only read immutable parent IDs before taking the same locks as lease creation.
	parents, err := q.LeaseParents(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return platform.New(domain.ErrLeaseNotFound)
	}
	if err != nil {
		return fmt.Errorf("postgres: find lease parents: %w", err)
	}
	if _, err := q.LockProperty(ctx, parents.PropertyID); err != nil {
		return fmt.Errorf("postgres: lock renewal property: %w", err)
	}
	if _, err := q.LockRoom(ctx, parents.RoomID); err != nil {
		return fmt.Errorf("postgres: lock renewal room: %w", err)
	}
	// At READ COMMITTED the subsequent schedule query sees receipts committed while waiting.
	return lockLeaseForCollection(ctx, q, id, domain.ErrLeaseNotFound)
}

func (s LeaseStore) SaveRenewal(ctx context.Context, in application.RenewalInput, preview application.LeasePreview, actorID string, at time.Time) error {
	tx, ok := postgres.Conn(ctx, s.Pool).(pgx.Tx)
	if !ok {
		return errors.New("postgres: renewal outside a transaction")
	}
	q := queries.New(tx)
	changeID, err := q.InsertRenewalChange(ctx, queries.InsertRenewalChangeParams{
		LeaseID: in.LeaseID, EffectiveStart: leaseDate(preview.NewPeriods[0].StartDate),
		EndDate: leaseDate(in.EndDate), MonthlyRent: int64(in.MonthlyRent),
		ActorID: actorID, ChangedAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("postgres: record renewal: %w", err)
	}
	return applyLeaseChange(ctx, q, in.LeaseID, changeID, preview)
}

func applyLeaseChange(ctx context.Context, q *queries.Queries, leaseID, changeID string, preview application.LeasePreview) error {
	marked, err := q.SupersedeRentCharges(ctx, queries.SupersedeRentChargesParams{
		LeaseID: leaseID, ChangeID: changeID, ChargeIds: preview.ReplacedIDs,
	})
	if err != nil {
		return fmt.Errorf("postgres: supersede rent charges: %w", err)
	}
	if marked != int64(len(preview.ReplacedIDs)) {
		return fmt.Errorf("postgres: superseded %d of %d charges", marked, len(preview.ReplacedIDs))
	}

	updated, err := q.ApplyLeaseChange(ctx, queries.ApplyLeaseChangeParams{LeaseID: leaseID, ChangeID: changeID})
	if err != nil {
		return fmt.Errorf("postgres: apply lease change: %w", err)
	}
	if updated != 1 {
		return fmt.Errorf("postgres: updated %d leases for change", updated)
	}
	return insertRentCharges(ctx, q, leaseID, preview.NewPeriods)
}
