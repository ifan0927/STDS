package application

import (
	"context"
	"math"
	"slices"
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
	// Omit absent inputs to preserve the idempotency hash of older requests.
	DepositReceipt *NewDepositReceipt `json:",omitempty"`
	NewTenant      *NewParty          `json:",omitempty"`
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
	AllowedActions                       []string
	BlockedActions                       []BlockedAction
}

// The room and its property can disappear between the initial lookup and the locks.
func leaseRoomLookupError(err error) error {
	errs := platform.AsErrors(err)
	if len(errs) == 1 && (errs[0].Code == domain.ErrRoomNotFound || errs[0].Code == domain.ErrPropertyNotFound) {
		return platform.AtField(domain.ErrLeaseRoomUnknown, "roomId")
	}
	return err
}

func (l leaseCases) prepareTenantIdentity(in NewLease) (NewLease, error) {
	if in.NewTenant == nil {
		return in, nil
	}
	tenant, err := l.tenantDetails.preparePartyIdentity(*in.NewTenant)
	if err != nil {
		return NewLease{}, err
	}
	in.NewTenant = &tenant
	return in, nil
}

func newTenantFields(fields platform.Errors) platform.Errors {
	var errs platform.Errors
	for _, field := range fields {
		errs = append(errs, platform.AtField(field.Code, "newTenant."+field.Field))
	}
	return errs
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
	var newTenant Party
	if (in.TenantID == "") == (in.NewTenant == nil) {
		errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "tenantId"))
	} else if tenant := in.NewTenant; tenant != nil {
		newTenant.IdentityType = tenant.IdentityType
		// The contact check includes any identity error from preparation.
		fields := platform.AsErrors(tenant.applyTo(&newTenant, c.Now, nil))
		fields = append(fields, domain.ValidateNewTenantContact(tenant.Phones, tenant.IdentityType, tenant.identityErr)...)
		errs = append(errs, newTenantFields(fields)...)
	} else if tenant, err := l.parties.LockPartyByID(ctx, in.TenantID); err != nil {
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

	if in.NewTenant != nil {
		in.TenantID, err = l.tenantDetails.insertParty(ctx, newTenant, *in.NewTenant)
		if err != nil {
			if fields := platform.AsErrors(err); len(fields) == 1 && fields[0].Code == domain.ErrPartyIdentityTaken {
				return Lease{}, newTenantFields(fields)
			}
			return Lease{}, err
		}
		// Only the assigned ID belongs in the lease and its saved replay result.
		in.NewTenant = nil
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
	lease.describeActions(c.Actor, false, nil)
	// New rent charges have no receipts or supplements. Only the deposit can be paid at creation.
	charges := make([]LeaseCharge, len(lease.RentCharges))
	for i, period := range lease.RentCharges {
		charges[i] = LeaseCharge{Kind: "rent", RentPeriod: period}
	}
	lease.describeRentAdjustment(c.Actor, false, charges)
	lease.describeRenewal(c.Actor, false, false)
	return lease, nil
}

type DepositReceipt struct {
	ID, HandlerName, Method string
	ReceivedDate            time.Time
	Amount                  int
}

type OtherLease struct {
	ID, TenantName     string
	StartDate, EndDate time.Time
	Status             domain.LeaseStatus
}

type LeaseCharge struct {
	BillingHalfMonths int
	RentPeriod
	Supplement                                        bool
	Cycle                                             string
	MonthlyRent                                       int
	ID, Kind, AdjustedByName                          string
	AdjustedAt                                        time.Time
	OriginalAmount, ReceivedAmount, OutstandingAmount int
	Settled                                           bool
	Status                                            string
	OverdueDays                                       int
	AllowedActions                                    []string
	BlockedActions                                    []BlockedAction
}

type LeaseReceipt struct {
	VoidedReceipt
	Kind, Cycle        string
	StartDate, EndDate time.Time
	RecordedAt         time.Time
	AllowedActions     []string
}

type LeaseChange struct {
	Kind, ChangedByName                                    string
	ChangedAt, PreviousEndDate, NewEndDate, EffectiveStart time.Time
	PreviousMonthlyRent, NewMonthlyRent                    int
}

type NextRent struct {
	StartDate   time.Time
	MonthlyRent int
}

// Charges are ordered by start date. The first period also covers the
// pre-lease display, and the last stays current after expiry.
func (lease *LeaseDetails) describeRent(today time.Time) int {
	months := lease.BillingHalfMonths
	found := false
	var fullStart time.Time
	for i, c := range lease.Charges {
		if c.Kind != "rent" {
			continue
		}
		// A renewal can add multiple supplements beyond the end date
		// recorded by an earlier adjustment. They inherit the original rent.
		if !c.Supplement {
			fullStart = c.StartDate
		}
		if !found || !c.StartDate.After(today) {
			lease.MonthlyRent = c.MonthlyRent
			if c.BillingHalfMonths > 0 {
				months = c.BillingHalfMonths
			}
			found = true
		} else if c.MonthlyRent != lease.MonthlyRent && !lease.keptRent(i, fullStart) {
			lease.NextRent = &NextRent{StartDate: c.StartDate, MonthlyRent: c.MonthlyRent}
			break
		}
	}
	return months
}

// Changes are newest first. Only the last adjustment covering this period
// determines whether its rent was retained. A later void does not reprice it.
func (lease *LeaseDetails) keptRent(i int, fullStart time.Time) bool {
	charge := lease.Charges[i]
	for _, change := range lease.Changes {
		if change.Kind != "rent" || fullStart.Before(change.EffectiveStart) || fullStart.After(change.NewEndDate) {
			continue
		}
		if charge.MonthlyRent == change.NewMonthlyRent {
			return false
		}
		paid := slices.ContainsFunc(lease.Receipts, func(r LeaseReceipt) bool {
			return r.ChargeID == charge.ID && !r.RecordedAt.After(change.ChangedAt) &&
				(r.VoidedAt.IsZero() || r.VoidedAt.After(change.ChangedAt))
		})
		nextSupplement := i+1 < len(lease.Charges) && lease.Charges[i+1].Supplement
		return !charge.AdjustedAt.IsZero() || !domain.CanStartRentAdjustment(paid, charge.Supplement, nextSupplement)
	}
	return false
}

type LeaseDetails struct {
	Changes               []LeaseChange
	NextRent              *NextRent
	Voided, PropertyEnded bool
	Charges               []LeaseCharge
	Receipts              []LeaseReceipt
	OtherLeases           []OtherLease
	DepositReceipts       []DepositReceipt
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
	today := domain.TaipeiDate(c.Now)
	lease.Status, lease.DaysToEnd = domain.LeaseState(today, calendarDate(lease.StartDate), calendarDate(lease.EndDate))
	if lease.Voided {
		lease.Status = domain.LeaseVoided
	}
	for i := range lease.OtherLeases {
		other := &lease.OtherLeases[i]
		other.Status, _ = domain.LeaseState(today, calendarDate(other.StartDate), calendarDate(other.EndDate))
	}
	months := lease.describeRent(midnightUTC(today))
	lease.AmountDue, err = domain.AmountDue(lease.MonthlyRent, months)
	if err != nil {
		return LeaseDetails{}, err
	}
	lease.describeActions(c.Actor, lease.Voided, lease.Receipts)
	lease.describeCollections(c.Actor, today)
	lease.describeRentAdjustment(c.Actor, lease.Voided, lease.Charges)
	lease.describeRenewal(c.Actor, lease.Voided, lease.PropertyEnded)
	for _, charge := range lease.RentCharges {
		lease.RentTotalAmount += charge.AmountDue
	}
	return lease, nil
}

func (lease *Lease) describeActions(actor usecase.Actor, voided bool, receipts []LeaseReceipt) {
	lease.AllowedActions = []string{}
	lease.BlockedActions = []BlockedAction{}
	if voided || !usecase.Allowed(actor, usecase.ActionLeaseVoid) {
		return
	}
	action := string(usecase.ActionLeaseVoid)
	if slices.ContainsFunc(receipts, func(r LeaseReceipt) bool {
		return r.Kind == "rent" && r.VoidedAt.IsZero()
	}) {
		lease.BlockedActions = []BlockedAction{{Action: action, Reason: domain.ErrLeaseHasRentReceipts.Message()}}
		return
	}
	lease.AllowedActions = []string{action}
}

type VoidLeaseInput struct {
	LeaseID, Reason string
}

type LeaseVoid struct {
	LeaseID, Reason, VoidedByName string
	VoidedAt                      time.Time
}

func (l leaseCases) voidLease(ctx context.Context, c usecase.Call, in VoidLeaseInput) (LeaseVoid, error) {
	hasRentReceipts, err := l.store.LockLeaseForVoid(ctx, in.LeaseID)
	if err != nil {
		return LeaseVoid{}, err
	}
	reason, invalid := domain.ValidateLeaseVoid(hasRentReceipts, in.Reason)
	if invalid != nil {
		return LeaseVoid{}, invalid
	}
	out := LeaseVoid{LeaseID: in.LeaseID, Reason: reason, VoidedAt: c.Now.Truncate(time.Microsecond)}
	out.VoidedByName, err = l.store.VoidLeaseAndDepositReceipts(ctx, out, c.Actor.UserID)
	if err != nil {
		return LeaseVoid{}, err
	}
	return out, nil
}

type VoidReceiptInput struct {
	LeaseID, ReceiptID, Reason string
}

type Receipt struct {
	ID, ChargeID, Method, HandlerName string
	Amount                            int
	ReceivedDate                      time.Time
	IsSettlement                      bool
}

type VoidedReceipt struct {
	Receipt
	Reason, VoidedByName string
	VoidedAt             time.Time
}

func (l leaseCases) voidReceipt(ctx context.Context, c usecase.Call, in VoidReceiptInput) (VoidedReceipt, error) {
	receipt, voided, err := l.store.LockLeaseAndReadReceipt(ctx, in.LeaseID, in.ReceiptID)
	if err != nil {
		return VoidedReceipt{}, err
	}
	reason, invalid := domain.ValidateReceiptVoid(voided, in.Reason)
	if invalid != nil {
		return VoidedReceipt{}, invalid
	}
	out := VoidedReceipt{Receipt: receipt, Reason: reason, VoidedAt: c.Now.Truncate(time.Microsecond)}
	out.VoidedByName, err = l.store.InsertReceiptVoid(ctx, out, c.Actor.UserID)
	if err != nil {
		return VoidedReceipt{}, err
	}
	return out, nil
}

type AdjustChargeInput struct {
	LeaseID, ChargeID string
	Amount            int
}

type AdjustedCharge struct {
	ChargeID, AdjustedByName  string
	OriginalAmount, AmountDue int
	AdjustedAt                time.Time
}

func (l leaseCases) adjustCharge(ctx context.Context, c usecase.Call, in AdjustChargeInput) (AdjustedCharge, error) {
	original, current, hasReceipts, err := l.store.LockLeaseAndReadCharge(ctx, in.LeaseID, in.ChargeID)
	if err != nil {
		return AdjustedCharge{}, err
	}
	if invalid := domain.ValidateChargeAdjustment(current, in.Amount, hasReceipts); invalid != nil {
		return AdjustedCharge{}, invalid
	}
	out := AdjustedCharge{
		ChargeID: in.ChargeID, OriginalAmount: original, AmountDue: in.Amount,
		AdjustedAt: c.Now.Truncate(time.Microsecond),
	}
	out.AdjustedByName, err = l.store.InsertChargeAdjustment(ctx, out, current, c.Actor.UserID)
	if err != nil {
		return AdjustedCharge{}, err
	}
	return out, nil
}

func (lease *LeaseDetails) describeCollections(actor usecase.Actor, today domain.Date) {
	for i := range lease.Charges {
		charge := &lease.Charges[i]
		charge.Status, charge.OverdueDays = domain.CollectionState(today, calendarDate(charge.DueDate),
			charge.AmountDue, charge.ReceivedAmount, charge.OutstandingAmount, charge.Settled)
		charge.AllowedActions = []string{}
		charge.BlockedActions = nil
		if lease.Voided {
			continue
		}
		if usecase.Allowed(actor, usecase.ActionChargeAdjust) {
			action := string(usecase.ActionChargeAdjust)
			if charge.ReceivedAmount > 0 {
				charge.BlockedActions = []BlockedAction{{Action: action, Reason: domain.ErrChargeHasReceipts.Message()}}
			} else {
				charge.AllowedActions = append(charge.AllowedActions, action)
			}
		}
		if charge.OutstandingAmount > 0 && usecase.Allowed(actor, usecase.ActionReceiptCreate) {
			charge.AllowedActions = append(charge.AllowedActions, string(usecase.ActionReceiptCreate))
		}
	}
	for i := range lease.Receipts {
		receipt := &lease.Receipts[i]
		receipt.AllowedActions = []string{}
		if !lease.Voided && receipt.VoidedAt.IsZero() && usecase.Allowed(actor, usecase.ActionReceiptVoid) {
			receipt.AllowedActions = append(receipt.AllowedActions, string(usecase.ActionReceiptVoid))
		}
	}
	slices.SortStableFunc(lease.Receipts, func(a, b LeaseReceipt) int {
		if order := b.ReceivedDate.Compare(a.ReceivedDate); order != 0 {
			return order
		}
		return b.RecordedAt.Compare(a.RecordedAt)
	})
}

type CreateReceiptsInput struct {
	LeaseID, Method  string
	ReceivedDate     time.Time
	Items            []NewReceiptItem
	ConfirmDuplicate bool `json:",omitempty"`
}

type NewReceiptItem struct {
	ChargeID string
	Amount   int
	Settle   bool `json:",omitempty"`
}

type CreatedReceipt struct {
	ID, ChargeID string
	Amount       int
}

func (l leaseCases) createReceipts(ctx context.Context, c usecase.Call, in CreateReceiptsInput) ([]CreatedReceipt, error) {
	outstanding, err := l.store.LockLeaseAndReadOutstanding(ctx, in.LeaseID)
	if err != nil {
		return nil, err
	}
	items := make([]domain.ReceiptItem, len(in.Items))
	for i, item := range in.Items {
		items[i] = domain.ReceiptItem(item)
	}
	var errs platform.Errors
	if in.Method != "cash" && in.Method != "transfer" {
		errs = append(errs, platform.AtField(platform.ErrInvalidRequest, "method"))
	}
	errs = append(errs, domain.ValidateReceipts(items, outstanding, calendarDate(in.ReceivedDate), domain.TaipeiDate(c.Now))...)
	if len(errs) != 0 {
		return nil, errs
	}
	if !in.ConfirmDuplicate {
		recorded, err := l.store.RecordedReceiptAmounts(ctx, in.LeaseID, in.ReceivedDate, in.Method)
		if err != nil {
			return nil, err
		}
		if warnings := domain.ValidateReceiptDuplicates(items, recorded); len(warnings) != 0 {
			return nil, warnings
		}
	}
	out := make([]CreatedReceipt, len(in.Items))
	for i, item := range in.Items {
		receipt := Receipt{
			ChargeID: item.ChargeID, Amount: item.Amount, Method: in.Method, ReceivedDate: in.ReceivedDate,
			IsSettlement: item.Settle,
		}
		id, err := l.store.InsertReceipt(ctx, receipt, c.Actor.UserID, c.Now)
		if err != nil {
			return nil, err
		}
		out[i] = CreatedReceipt{ID: id, ChargeID: item.ChargeID, Amount: item.Amount}
	}
	return out, nil
}
