package api

import (
	"context"
	"fmt"

	"github.com/oapi-codegen/runtime/types"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/api"
)

func (h LeasingHandlers) CreateLease(ctx context.Context, req apigen.CreateLeaseRequestObject) (apigen.CreateLeaseResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	body := req.Body
	in := application.NewLease{
		RoomID:    body.RoomId.String(),
		StartDate: body.StartDate.Time, EndDate: body.EndDate.Time, Cycle: string(body.Cycle),
		MonthlyRent: body.MonthlyRent, BillingHalfMonths: body.BillingHalfMonths,
		DepositAmount: body.Deposit.Amount,
	}
	if body.TenantId != nil {
		in.TenantID = body.TenantId.String()
	}
	if body.NewTenant != nil {
		tenant := partyInput(*body.NewTenant)
		in.NewTenant = &tenant
	}
	if receipt := body.Deposit.Receipt; receipt != nil {
		in.DepositReceipt = &application.NewDepositReceipt{
			Method: string(receipt.Method), ReceivedDate: receipt.ReceivedDate.Time,
		}
	}
	lease, err := h.App.CreateLease.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	var receipts []application.DepositReceipt
	if receipt := lease.DepositReceipt; receipt != nil {
		receipts = append(receipts, application.DepositReceipt{
			ID: lease.DepositReceiptID, HandlerName: lease.DepositHandlerName, Amount: lease.DepositReceivedAmount,
			Method: receipt.Method, ReceivedDate: receipt.ReceivedDate,
		})
	}
	return leaseResponse(lease, receipts)
}

func leaseResponse(lease application.Lease, receipts []application.DepositReceipt) (apigen.CreateLease201JSONResponse, error) {
	out := apigen.CreateLease201JSONResponse{
		StartDate: types.Date{Time: lease.StartDate}, EndDate: types.Date{Time: lease.EndDate},
		Cycle: apigen.RentCycle(lease.Cycle), MonthlyRent: lease.MonthlyRent, BillingHalfMonths: lease.BillingHalfMonths,
		RentCharges:    make([]apigen.RentCharge, len(lease.RentCharges)),
		AllowedActions: append([]string{}, lease.AllowedActions...), BlockedActions: toBlockedActions(lease.BlockedActions),
	}
	out.Deposit.Amount = lease.DepositAmount
	out.Deposit.DueDate = types.Date{Time: lease.DepositDueDate}
	out.Deposit.ReceivedAmount = lease.DepositReceivedAmount
	out.Deposit.Receipts = []apigen.DepositReceipt{}
	for _, receipt := range receipts {
		item := apigen.DepositReceipt{
			Amount: receipt.Amount, Method: apigen.ReceiptMethod(receipt.Method),
			ReceivedDate: types.Date{Time: receipt.ReceivedDate}, HandlerName: receipt.HandlerName,
		}
		if err := item.Id.UnmarshalText([]byte(receipt.ID)); err != nil {
			return apigen.CreateLease201JSONResponse{}, fmt.Errorf("api: invalid deposit receipt ID: %w", err)
		}
		out.Deposit.Receipts = append(out.Deposit.Receipts, item)
	}
	if err := out.Id.UnmarshalText([]byte(lease.ID)); err != nil {
		return apigen.CreateLease201JSONResponse{}, fmt.Errorf("api: invalid lease ID: %w", err)
	}
	if err := out.RoomId.UnmarshalText([]byte(lease.RoomID)); err != nil {
		return apigen.CreateLease201JSONResponse{}, fmt.Errorf("api: invalid room ID: %w", err)
	}
	if err := out.TenantId.UnmarshalText([]byte(lease.TenantID)); err != nil {
		return apigen.CreateLease201JSONResponse{}, fmt.Errorf("api: invalid tenant ID: %w", err)
	}
	for i, charge := range lease.RentCharges {
		out.RentCharges[i] = apigen.RentCharge{
			StartDate: types.Date{Time: charge.StartDate}, EndDate: types.Date{Time: charge.EndDate},
			DueDate: types.Date{Time: charge.DueDate}, AmountDue: charge.AmountDue,
		}
	}
	return out, nil
}

func (h LeasingHandlers) GetLease(ctx context.Context, req apigen.GetLeaseRequestObject) (apigen.GetLeaseResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	lease, err := h.App.ViewLease.Execute(ctx, actor, req.Id.String())
	if err != nil {
		return nil, err
	}
	base, err := leaseResponse(lease.Lease, lease.DepositReceipts)
	if err != nil {
		return nil, err
	}
	out := apigen.GetLease200JSONResponse{
		Id: base.Id, StartDate: base.StartDate, EndDate: base.EndDate,
		Cycle: base.Cycle, MonthlyRent: base.MonthlyRent, BillingHalfMonths: base.BillingHalfMonths,
		Deposit: base.Deposit, RentCharges: make([]apigen.CurrentRentCharge, len(base.RentCharges)),
		AllowedActions: base.AllowedActions, BlockedActions: base.BlockedActions,
		Status: apigen.LeaseDetailsStatus(lease.Status), DaysToEnd: lease.DaysToEnd,
		AmountDue: lease.AmountDue, RentTotalAmount: lease.RentTotalAmount,
	}
	if next := lease.NextRent; next != nil {
		out.NextRent = &apigen.NextRent{StartDate: types.Date{Time: next.StartDate}, MonthlyRent: next.MonthlyRent}
	}
	changes := make([]apigen.LeaseChange, len(lease.Changes))
	for i, c := range lease.Changes {
		item := apigen.LeaseChange{
			Kind: apigen.LeaseChangeKind(c.Kind), ChangedAt: c.ChangedAt, ChangedByName: c.ChangedByName,
			PreviousMonthlyRent: c.PreviousMonthlyRent, NewMonthlyRent: c.NewMonthlyRent,
		}
		if c.Kind == "renewal" {
			item.PreviousEndDate = &types.Date{Time: c.PreviousEndDate}
			item.NewEndDate = &types.Date{Time: c.NewEndDate}
		} else {
			item.EffectiveStart = &types.Date{Time: c.EffectiveStart}
		}
		changes[i] = item
	}
	out.Changes = &changes
	for i, charge := range base.RentCharges {
		out.RentCharges[i] = apigen.CurrentRentCharge(charge)
	}
	out.Charges = make([]apigen.LeaseCharge, len(lease.Charges))
	for i, charge := range lease.Charges {
		item := apigen.LeaseCharge{
			Kind: apigen.LeaseChargeKind(charge.Kind), DueDate: types.Date{Time: charge.DueDate},
			OriginalAmount: charge.OriginalAmount, AmountDue: charge.AmountDue,
			ReceivedAmount: charge.ReceivedAmount, OutstandingAmount: charge.OutstandingAmount,
			Status: apigen.LeaseChargeStatus(charge.Status), OverdueDays: charge.OverdueDays,
			AllowedActions: charge.AllowedActions, BlockedActions: toBlockedActions(charge.BlockedActions),
		}
		if err := item.Id.UnmarshalText([]byte(charge.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid charge ID: %w", err)
		}
		if charge.Kind == "rent" {
			item.Cycle, item.MonthlyRent = new(apigen.RentCycle(charge.Cycle)), &charge.MonthlyRent
			item.StartDate, item.EndDate = &types.Date{Time: charge.StartDate}, &types.Date{Time: charge.EndDate}
		}
		if !charge.AdjustedAt.IsZero() {
			item.AdjustedAt, item.AdjustedByName = &charge.AdjustedAt, &charge.AdjustedByName
		}
		out.Charges[i] = item
	}
	out.Receipts = make([]apigen.LeaseReceipt, len(lease.Receipts))
	for i, receipt := range lease.Receipts {
		item := apigen.LeaseReceipt{
			Kind:   apigen.LeaseReceiptKind(receipt.Kind),
			Amount: receipt.Amount, Method: apigen.ReceiptMethod(receipt.Method),
			ReceivedDate: types.Date{Time: receipt.ReceivedDate}, HandlerName: receipt.HandlerName,
			RecordedAt: receipt.RecordedAt, IsSettlement: receipt.IsSettlement, AllowedActions: receipt.AllowedActions,
		}
		if err := item.Id.UnmarshalText([]byte(receipt.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid receipt ID: %w", err)
		}
		if err := item.ChargeId.UnmarshalText([]byte(receipt.ChargeID)); err != nil {
			return nil, fmt.Errorf("api: invalid receipt charge ID: %w", err)
		}
		if receipt.Kind == "rent" {
			item.Cycle = new(apigen.RentCycle(receipt.Cycle))
			item.StartDate, item.EndDate = &types.Date{Time: receipt.StartDate}, &types.Date{Time: receipt.EndDate}
		}
		if !receipt.VoidedAt.IsZero() {
			item.VoidedAt, item.VoidedByName, item.Reason = &receipt.VoidedAt, &receipt.VoidedByName, &receipt.Reason
		}
		out.Receipts[i] = item
	}
	out.OtherLeases = make([]apigen.OtherLease, len(lease.OtherLeases))
	for i, other := range lease.OtherLeases {
		item := apigen.OtherLease{
			TenantName: other.TenantName, Status: apigen.LeaseDetailsStatus(other.Status),
			StartDate: types.Date{Time: other.StartDate}, EndDate: types.Date{Time: other.EndDate},
		}
		if err := item.Id.UnmarshalText([]byte(other.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid other lease ID: %w", err)
		}
		out.OtherLeases[i] = item
	}
	out.Room.Id, out.Room.Number = base.RoomId, lease.RoomNumber
	out.Room.PropertyDisplayName = lease.PropertyDisplayName
	if err := out.Room.PropertyId.UnmarshalText([]byte(lease.PropertyID)); err != nil {
		return nil, fmt.Errorf("api: invalid property ID: %w", err)
	}
	out.Tenant.Id, out.Tenant.Name, out.Tenant.Phones = base.TenantId, lease.Tenant.Name, lease.Tenant.Phones
	out.Tenant.IdentityType = apigen.PartyIdentityType(lease.Tenant.IdentityType)
	out.Tenant.IdentityDisplay = lease.Tenant.IdentityDisplay
	return out, nil
}

func (h LeasingHandlers) VoidLease(ctx context.Context, req apigen.VoidLeaseRequestObject) (apigen.VoidLeaseResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.VoidLeaseInput{LeaseID: req.Id.String(), Reason: req.Body.Reason}
	void, err := h.App.VoidLease.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	return apigen.VoidLease200JSONResponse{
		Id: req.Id, VoidedByName: void.VoidedByName, VoidedAt: void.VoidedAt, Reason: void.Reason,
		AllowedActions: []string{}, BlockedActions: []apigen.BlockedAction{},
	}, nil
}

func (h LeasingHandlers) VoidReceipt(ctx context.Context, req apigen.VoidReceiptRequestObject) (apigen.VoidReceiptResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.VoidReceiptInput{
		LeaseID: req.Id.String(), ReceiptID: req.ReceiptId.String(), Reason: req.Body.Reason,
	}
	receipt, err := h.App.VoidReceipt.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	out := apigen.VoidReceipt200JSONResponse{
		Id: req.ReceiptId, Amount: receipt.Amount, Method: apigen.ReceiptMethod(receipt.Method),
		ReceivedDate: types.Date{Time: receipt.ReceivedDate}, HandlerName: receipt.HandlerName,
		VoidedByName: receipt.VoidedByName, VoidedAt: receipt.VoidedAt, Reason: receipt.Reason,
		AllowedActions: []string{},
	}
	if err := out.ChargeId.UnmarshalText([]byte(receipt.ChargeID)); err != nil {
		return nil, fmt.Errorf("api: invalid receipt charge ID: %w", err)
	}
	return out, nil
}

func (h LeasingHandlers) AdjustCharge(ctx context.Context, req apigen.AdjustChargeRequestObject) (apigen.AdjustChargeResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.AdjustChargeInput{
		LeaseID: req.Id.String(), ChargeID: req.ChargeId.String(), Amount: req.Body.Amount,
	}
	charge, err := h.App.AdjustCharge.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	return apigen.AdjustCharge200JSONResponse{
		ChargeId: req.ChargeId, OriginalAmount: charge.OriginalAmount, AmountDue: charge.AmountDue,
		AdjustedByName: charge.AdjustedByName, AdjustedAt: charge.AdjustedAt, AllowedActions: []string{},
	}, nil
}

func (h LeasingHandlers) CreateReceipts(ctx context.Context, req apigen.CreateReceiptsRequestObject) (apigen.CreateReceiptsResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.CreateReceiptsInput{
		LeaseID: req.Id.String(), Method: string(req.Body.Method), ReceivedDate: req.Body.ReceivedDate.Time,
		ConfirmDuplicate: req.Body.ConfirmDuplicate != nil && *req.Body.ConfirmDuplicate,
		Items:            make([]application.NewReceiptItem, len(req.Body.Items)),
	}
	for i, item := range req.Body.Items {
		in.Items[i] = application.NewReceiptItem{
			ChargeID: item.ChargeId.String(), Amount: item.Amount,
			Settle: item.Settle != nil && *item.Settle,
		}
	}
	receipts, err := h.App.CreateReceipts.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	out := apigen.CreateReceipts201JSONResponse{
		Receipts: make([]apigen.CreatedReceipt, len(receipts)), AllowedActions: []string{},
	}
	for i, receipt := range receipts {
		item := &out.Receipts[i]
		if err := item.Id.UnmarshalText([]byte(receipt.ID)); err != nil {
			return nil, fmt.Errorf("api: invalid receipt ID: %w", err)
		}
		if err := item.ChargeId.UnmarshalText([]byte(receipt.ChargeID)); err != nil {
			return nil, fmt.Errorf("api: invalid receipt charge ID: %w", err)
		}
		item.Amount = receipt.Amount
	}
	return out, nil
}

func (h LeasingHandlers) PreviewRentAdjustment(ctx context.Context, req apigen.PreviewRentAdjustmentRequestObject) (apigen.PreviewRentAdjustmentResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	preview, err := h.App.PreviewRentAdjustment.Execute(ctx, actor, application.RentAdjustmentInput{
		LeaseID: req.Id.String(), FromChargeID: req.Params.FromChargeId.String(), MonthlyRent: req.Params.MonthlyRent,
	})
	if err != nil {
		return nil, err
	}
	out, err := leasePreviewResponse(preview)
	return apigen.PreviewRentAdjustment200JSONResponse(out), err
}

func (h LeasingHandlers) AdjustRent(ctx context.Context, req apigen.AdjustRentRequestObject) (apigen.AdjustRentResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.AdjustRentInput{
		RentAdjustmentInput: application.RentAdjustmentInput{
			LeaseID: req.Id.String(), FromChargeID: req.Body.FromChargeId.String(), MonthlyRent: req.Body.MonthlyRent,
		},
		PreviewToken: req.Body.PreviewToken,
	}
	saved, err := h.App.AdjustRent.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	out, err := leasePreviewResponse(saved)
	return apigen.AdjustRent200JSONResponse(out), err
}

func (h LeasingHandlers) PreviewRenewal(ctx context.Context, req apigen.PreviewRenewalRequestObject) (apigen.PreviewRenewalResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	preview, err := h.App.PreviewRenewal.Execute(ctx, actor, application.RenewalInput{
		LeaseID: req.Id.String(), EndDate: req.Params.EndDate.Time, MonthlyRent: req.Params.MonthlyRent,
	})
	if err != nil {
		return nil, err
	}
	out, err := leasePreviewResponse(preview)
	return apigen.PreviewRenewal200JSONResponse(out), err
}

func (h LeasingHandlers) RenewLease(ctx context.Context, req apigen.RenewLeaseRequestObject) (apigen.RenewLeaseResponseObject, error) {
	actor, err := api.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := application.RenewLeaseInput{
		RenewalInput: application.RenewalInput{
			LeaseID: req.Id.String(), EndDate: req.Body.EndDate.Time, MonthlyRent: req.Body.MonthlyRent,
		},
		PreviewToken: req.Body.PreviewToken,
	}
	saved, err := h.App.RenewLease.ExecuteIdempotent(ctx, actor, req.Params.IdempotencyKey, in)
	if err != nil {
		return nil, err
	}
	out, err := leasePreviewResponse(saved)
	return apigen.RenewLease200JSONResponse(out), err
}

func leasePreviewResponse(preview application.LeasePreview) (apigen.LeasePreview, error) {
	out := apigen.LeasePreview{
		AllowedActions: []string{}, PreviewToken: preview.PreviewToken,
		WithReceipts: preview.WithReceipts, TotalAmount: preview.TotalAmount,
		ReplacedChargeIds:     make([]types.UUID, len(preview.ReplacedIDs)),
		KeptAdjustedChargeIds: make([]types.UUID, len(preview.KeptAdjustedIDs)),
	}
	for i, id := range preview.ReplacedIDs {
		if err := out.ReplacedChargeIds[i].UnmarshalText([]byte(id)); err != nil {
			return out, fmt.Errorf("api: invalid replaced charge ID: %w", err)
		}
	}
	for i, id := range preview.KeptAdjustedIDs {
		if err := out.KeptAdjustedChargeIds[i].UnmarshalText([]byte(id)); err != nil {
			return out, fmt.Errorf("api: invalid adjusted charge ID: %w", err)
		}
	}
	for _, p := range preview.NewPeriods {
		out.NewPeriods = append(out.NewPeriods, apigen.LeasePreviewPeriod{
			StartDate: types.Date{Time: p.StartDate}, EndDate: types.Date{Time: p.EndDate}, DueDate: types.Date{Time: p.DueDate},
			MonthlyRent: p.MonthlyRent, AmountDue: p.AmountDue, Supplement: p.Supplement, Merged: p.Merged,
		})
	}
	return out, nil
}
