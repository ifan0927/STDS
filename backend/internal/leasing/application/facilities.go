package application

import (
	"context"

	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

type FacilityFilter struct {
	Page, PageSize   int
	Sort, Query      string
	Category, Status string
}

type Facility struct {
	ID, Name       string
	Category       domain.Category
	Status         domain.Status
	AllowedActions []string
}

type FacilityPage struct {
	Items []Facility
	Total int
}

type NewFacility struct {
	Category string
	Name     string
}

type FacilityRename struct {
	ID, Name string
}

type FacilityStore interface {
	ListFacilities(context.Context, FacilityFilter) (FacilityPage, error)
	CreateFacility(context.Context, domain.Category, string) (Facility, error)
	LockFacilityByID(context.Context, string) (Facility, error)
	UpdateFacilityName(context.Context, string, string) error
	UpdateFacilityStatus(context.Context, string, domain.Status) error
}

type Service struct {
	ListProperties  usecase.UseCase[PropertyFilter, PropertyPage]
	ViewProperty    usecase.UseCase[string, Property]
	CreateProperty  usecase.UseCase[NewProperty, Property]
	UpdateProperty  usecase.UseCase[PropertyUpdate, Property]
	EndProperty     usecase.UseCase[string, Property]
	RestoreProperty usecase.UseCase[string, Property]
	DeleteProperty  usecase.UseCase[string, struct{}]

	ListRooms      usecase.UseCase[RoomFilter, RoomPage]
	ViewRoom       usecase.UseCase[string, Room]
	CreateRoom     usecase.UseCase[NewRoom, Room]
	UpdateRoom     usecase.UseCase[RoomUpdate, Room]
	DeactivateRoom usecase.UseCase[string, Room]
	RestoreRoom    usecase.UseCase[string, Room]
	DeleteRoom     usecase.UseCase[string, struct{}]

	ListWorkbenchRows  usecase.UseCase[WorkbenchFilter, WorkbenchPage]
	PreviewRentPeriods usecase.UseCase[RentPreviewInput, RentPreview]
	ViewLease          usecase.UseCase[string, LeaseDetails]
	CreateLease        usecase.UseCase[NewLease, Lease]
	VoidLease          usecase.UseCase[VoidLeaseInput, LeaseVoid]
	AdjustRent         usecase.UseCase[AdjustRentInput, LeasePreview]
	RenewLease         usecase.UseCase[RenewLeaseInput, LeasePreview]
	AdjustCharge       usecase.UseCase[AdjustChargeInput, AdjustedCharge]
	CreateReceipts     usecase.UseCase[CreateReceiptsInput, []CreatedReceipt]
	VoidReceipt        usecase.UseCase[VoidReceiptInput, VoidedReceipt]

	PreviewRentAdjustment usecase.UseCase[RentAdjustmentInput, LeasePreview]
	PreviewRenewal        usecase.UseCase[RenewalInput, LeasePreview]

	ListParties         usecase.UseCase[PartyFilter, PartyPage]
	CreateParty         usecase.UseCase[NewParty, Party]
	FindPartyByIdentity usecase.UseCase[PartyIdentityQuery, Party]
	ViewParty           usecase.UseCase[string, Party]
	ViewPartyIdentity   usecase.UseCase[string, string]
	UpdateParty         usecase.UseCase[PartyUpdate, Party]
	DeleteParty         usecase.UseCase[string, struct{}]

	ListFacilities usecase.UseCase[FacilityFilter, FacilityPage]
	CreateFacility usecase.UseCase[NewFacility, Facility]

	RenameFacility     usecase.UseCase[FacilityRename, Facility]
	DeactivateFacility usecase.UseCase[string, Facility]
	RestoreFacility    usecase.UseCase[string, Facility]
}

// Each status change has a distinct permission and audit action.
var facilityActions = map[domain.Status]usecase.Action{
	domain.Inactive: usecase.ActionFacilityDeactivate,
	domain.Active:   usecase.ActionFacilityRestore,
}

func describeFacility(actor usecase.Actor, item Facility) Facility {
	item.AllowedActions = []string{}
	if item.Status.CanRename() && usecase.Allowed(actor, usecase.ActionFacilityRename) {
		item.AllowedActions = append(item.AllowedActions, string(usecase.ActionFacilityRename))
	}
	for _, next := range []domain.Status{domain.Inactive, domain.Active} {
		action := facilityActions[next]
		if item.Status.CanTransitionTo(next) && usecase.Allowed(actor, action) {
			item.AllowedActions = append(item.AllowedActions, string(action))
		}
	}
	return item
}

func NewService(deps *usecase.Deps, store FacilityStore, parties PartyStore, properties PropertyStore, rooms RoomStore, leases LeaseStore, identities IdentityProtector) *Service {
	property := propertyCases{store: properties, parties: parties}
	auditProperty := usecase.AuditTarget(func(_ NewProperty, out Property) (string, string) {
		return "property", out.ID
	})
	auditPropertyUpdate := usecase.AuditTarget(func(_ PropertyUpdate, out Property) (string, string) {
		return "property", out.ID
	})
	auditPropertyStatus := usecase.AuditTarget(func(_ string, out Property) (string, string) {
		return "property", out.ID
	})
	auditPropertyDelete := usecase.AuditTarget(func(id string, _ struct{}) (string, string) {
		return "property", id
	})
	room := roomCases{store: rooms, properties: properties}
	auditRoom := usecase.AuditTarget(func(_ NewRoom, out Room) (string, string) {
		return "room", out.ID
	})
	auditRoomUpdate := usecase.AuditTarget(func(_ RoomUpdate, out Room) (string, string) {
		return "room", out.ID
	})
	auditRoomStatus := usecase.AuditTarget(func(_ string, out Room) (string, string) {
		return "room", out.ID
	})
	auditRoomDelete := usecase.AuditTarget(func(id string, _ struct{}) (string, string) {
		return "room", id
	})
	p := partyCases{store: parties, identities: identities}
	lease := leaseCases{tenantDetails: p, store: leases, properties: properties, rooms: rooms, parties: parties}
	auditLease := usecase.AuditTarget(func(_ NewLease, out Lease) (string, string) {
		return "lease", out.ID
	})
	auditLeaseVoid := usecase.AuditTarget(func(in VoidLeaseInput, _ LeaseVoid) (string, string) {
		return "lease", in.LeaseID
	})
	auditRenewal := usecase.AuditTarget(func(in RenewLeaseInput, _ LeasePreview) (string, string) {
		return "lease", in.LeaseID
	})
	auditRent := usecase.AuditTarget(func(in AdjustRentInput, _ LeasePreview) (string, string) {
		return "lease", in.LeaseID
	})
	auditAdjustment := usecase.AuditTarget(func(_ AdjustChargeInput, out AdjustedCharge) (string, string) {
		return "charge", out.ChargeID
	})
	auditReceipts := usecase.AuditTarget(func(in CreateReceiptsInput, _ []CreatedReceipt) (string, string) {
		return "lease", in.LeaseID
	})
	auditVoid := usecase.AuditTarget(func(_ VoidReceiptInput, out VoidedReceipt) (string, string) {
		return "receipt", out.ID
	})
	auditParty := usecase.AuditTarget(func(_ NewParty, out Party) (string, string) {
		return "party", out.ID
	})
	auditPartyIdentity := usecase.AuditTarget(func(id string, _ string) (string, string) {
		return "party", id
	})
	auditPartyUpdate := usecase.AuditTarget(func(_ PartyUpdate, out Party) (string, string) {
		return "party", out.ID
	})
	auditPartyDelete := usecase.AuditTarget(func(id string, _ struct{}) (string, string) {
		return "party", id
	})
	list := func(ctx context.Context, c usecase.Call, f FacilityFilter) (FacilityPage, error) {
		if platform.HasControlCharacter(f.Query) {
			return FacilityPage{}, platform.AtField(platform.ErrInvalidRequest, "q")
		}
		page, err := store.ListFacilities(ctx, f)
		if err != nil {
			return FacilityPage{}, err
		}
		for i, item := range page.Items {
			page.Items[i] = describeFacility(c.Actor, item)
		}
		return page, nil
	}
	create := func(ctx context.Context, c usecase.Call, in NewFacility) (Facility, error) {
		category := domain.Category(in.Category)
		name, err := domain.ValidateNewFacility(category, in.Name)
		if err != nil {
			return Facility{}, err
		}
		item, err := store.CreateFacility(ctx, category, name)
		if err != nil {
			return Facility{}, err
		}
		return describeFacility(c.Actor, item), nil
	}
	rename := func(ctx context.Context, c usecase.Call, in FacilityRename) (Facility, error) {
		item, err := store.LockFacilityByID(ctx, in.ID)
		if err != nil {
			return Facility{}, err
		}
		if !item.Status.CanRename() {
			return Facility{}, platform.New(domain.ErrFacilityState)
		}
		item.Name, err = domain.ValidateNewFacility(item.Category, in.Name)
		if err != nil {
			return Facility{}, err
		}
		if err := store.UpdateFacilityName(ctx, item.ID, item.Name); err != nil {
			return Facility{}, err
		}
		return describeFacility(c.Actor, item), nil
	}
	change := func(next domain.Status) func(context.Context, usecase.Call, string) (Facility, error) {
		return func(ctx context.Context, c usecase.Call, id string) (Facility, error) {
			item, err := store.LockFacilityByID(ctx, id)
			if err != nil {
				return Facility{}, err
			}
			if !item.Status.CanTransitionTo(next) {
				return Facility{}, platform.New(domain.ErrFacilityState)
			}
			if err := store.UpdateFacilityStatus(ctx, item.ID, next); err != nil {
				return Facility{}, err
			}
			item.Status = next
			return describeFacility(c.Actor, item), nil
		}
	}
	audit := usecase.AuditTarget(func(_ NewFacility, out Facility) (string, string) {
		return "facility", out.ID
	})
	auditRename := usecase.AuditTarget(func(_ FacilityRename, out Facility) (string, string) {
		return "facility", out.ID
	})
	auditChange := usecase.AuditTarget(func(_ string, out Facility) (string, string) {
		return "facility", out.ID
	})
	return &Service{
		ListProperties:  usecase.New(deps, usecase.ActionPropertyList, usecase.NoAudit[PropertyFilter, PropertyPage](), property.listProperties),
		ViewProperty:    usecase.New(deps, usecase.ActionPropertyView, usecase.NoAudit[string, Property](), property.viewProperty),
		CreateProperty:  usecase.New(deps, usecase.ActionPropertyCreate, auditProperty, property.createProperty),
		UpdateProperty:  usecase.New(deps, usecase.ActionPropertyUpdate, auditPropertyUpdate, property.updateProperty),
		EndProperty:     usecase.New(deps, propertyStatusActions[domain.Ended], auditPropertyStatus, property.endProperty),
		RestoreProperty: usecase.New(deps, propertyStatusActions[domain.Managed], auditPropertyStatus, property.restoreProperty),
		DeleteProperty:  usecase.New(deps, usecase.ActionPropertyDelete, auditPropertyDelete, property.deleteProperty),

		ListRooms:      usecase.New(deps, usecase.ActionRoomList, usecase.NoAudit[RoomFilter, RoomPage](), room.listRooms),
		ViewRoom:       usecase.New(deps, usecase.ActionRoomView, usecase.NoAudit[string, Room](), room.viewRoom),
		CreateRoom:     usecase.New(deps, usecase.ActionRoomCreate, auditRoom, room.createRoom),
		UpdateRoom:     usecase.New(deps, usecase.ActionRoomUpdate, auditRoomUpdate, room.updateRoom),
		DeactivateRoom: usecase.New(deps, roomStatusActions[domain.RoomInactive], auditRoomStatus, room.deactivateRoom),
		RestoreRoom:    usecase.New(deps, roomStatusActions[domain.Rentable], auditRoomStatus, room.restoreRoom),
		DeleteRoom:     usecase.New(deps, usecase.ActionRoomDelete, auditRoomDelete, room.deleteRoom),

		ListWorkbenchRows: usecase.New(deps, usecase.ActionWorkbenchList,
			usecase.NoAudit[WorkbenchFilter, WorkbenchPage](), lease.listWorkbenchRows),
		PreviewRentPeriods: usecase.New(deps, usecase.ActionLeasePreviewRentPeriods,
			usecase.NoAudit[RentPreviewInput, RentPreview](), room.previewRentPeriods),
		ViewLease:      usecase.New(deps, usecase.ActionLeaseView, usecase.NoAudit[string, LeaseDetails](), lease.viewLease),
		CreateLease:    usecase.New(deps, usecase.ActionLeaseCreate, auditLease, lease.createLease, lease.prepareTenantIdentity),
		VoidLease:      usecase.New(deps, usecase.ActionLeaseVoid, auditLeaseVoid, lease.voidLease),
		RenewLease:     usecase.New(deps, usecase.ActionLeaseRenew, auditRenewal, lease.renewLease),
		AdjustRent:     usecase.New(deps, usecase.ActionLeaseAdjustRent, auditRent, lease.adjustRent),
		AdjustCharge:   usecase.New(deps, usecase.ActionChargeAdjust, auditAdjustment, lease.adjustCharge),
		CreateReceipts: usecase.New(deps, usecase.ActionReceiptCreate, auditReceipts, lease.createReceipts),
		VoidReceipt:    usecase.New(deps, usecase.ActionReceiptVoid, auditVoid, lease.voidReceipt),

		PreviewRentAdjustment: usecase.New(deps, usecase.ActionLeasePreviewRentAdjustment,
			usecase.NoAudit[RentAdjustmentInput, LeasePreview](), lease.previewRentAdjustment),
		PreviewRenewal: usecase.New(deps, usecase.ActionLeasePreviewRenewal,
			usecase.NoAudit[RenewalInput, LeasePreview](), lease.previewRenewal),

		ListParties:         usecase.New(deps, usecase.ActionPartyList, usecase.NoAudit[PartyFilter, PartyPage](), p.listParties),
		CreateParty:         usecase.New(deps, usecase.ActionPartyCreate, auditParty, p.createParty, p.preparePartyIdentity),
		FindPartyByIdentity: usecase.New(deps, usecase.ActionPartyFindByIdentity, usecase.NoAudit[PartyIdentityQuery, Party](), p.findPartyByIdentity),
		ViewParty:           usecase.New(deps, usecase.ActionPartyView, usecase.NoAudit[string, Party](), p.viewParty),
		ViewPartyIdentity:   usecase.New(deps, usecase.ActionPartyViewIdentity, auditPartyIdentity, p.viewPartyIdentity),
		UpdateParty:         usecase.New(deps, usecase.ActionPartyUpdate, auditPartyUpdate, p.updateParty),
		DeleteParty:         usecase.New(deps, usecase.ActionPartyDelete, auditPartyDelete, p.deleteParty),

		ListFacilities: usecase.New(deps, usecase.ActionFacilityList, usecase.NoAudit[FacilityFilter, FacilityPage](), list),
		CreateFacility: usecase.New(deps, usecase.ActionFacilityCreate, audit, create),

		RenameFacility:     usecase.New(deps, usecase.ActionFacilityRename, auditRename, rename),
		DeactivateFacility: usecase.New(deps, facilityActions[domain.Inactive], auditChange, change(domain.Inactive)),
		RestoreFacility:    usecase.New(deps, facilityActions[domain.Active], auditChange, change(domain.Active)),
	}
}
