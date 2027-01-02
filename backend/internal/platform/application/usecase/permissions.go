package usecase

import (
	"maps"
	"slices"
)

// Role is a job function assigned to people. Assignments live in the
// database; what each role may do is decided only by the matrix below.
type Role string

// Action names one operation: "<module>.<resource>.<verb>".
type Action string

// Roles (docs/adr/0015 and docs/adr/0028). A person may hold several, or none.
const (
	RoleAdmin          Role = "admin"           // every action
	RoleScrivenerStaff Role = "scrivener_staff" // scrivener module
	RoleLeasingStaff   Role = "leasing_staff"   // leasing module
)

// roles lists every role that can be assigned. The matrix may only name
// roles listed here.
var roles = []Role{RoleAdmin, RoleScrivenerStaff, RoleLeasingStaff}

// Use case actions: every one needs a row in the matrix.
const (
	ActionFacilityRename     Action = "leasing.facility.rename"
	ActionFacilityDeactivate Action = "leasing.facility.deactivate"
	ActionFacilityRestore    Action = "leasing.facility.restore"

	ActionPropertyList    Action = "leasing.property.list"
	ActionPropertyView    Action = "leasing.property.view"
	ActionPropertyCreate  Action = "leasing.property.create"
	ActionPropertyUpdate  Action = "leasing.property.update"
	ActionPropertyEnd     Action = "leasing.property.end"
	ActionPropertyRestore Action = "leasing.property.restore"
	ActionPropertyDelete  Action = "leasing.property.delete"
	ActionRoomList        Action = "leasing.room.list"
	ActionRoomView        Action = "leasing.room.view"
	ActionRoomCreate      Action = "leasing.room.create"
	ActionRoomUpdate      Action = "leasing.room.update"
	ActionRoomDeactivate  Action = "leasing.room.deactivate"
	ActionRoomRestore     Action = "leasing.room.restore"
	ActionRoomDelete      Action = "leasing.room.delete"

	ActionWorkbenchList           Action = "leasing.workbench.list"
	ActionLeaseView               Action = "leasing.lease.view"
	ActionLeaseCreate             Action = "leasing.lease.create"
	ActionLeaseVoid               Action = "leasing.lease.void"
	ActionLeaseAdjustRent         Action = "leasing.lease.adjust_rent"
	ActionLeaseRenew              Action = "leasing.lease.renew"
	ActionChargeAdjust            Action = "leasing.charge.adjust"
	ActionReceiptCreate           Action = "leasing.receipt.create"
	ActionReceiptVoid             Action = "leasing.receipt.void"
	ActionLeasePreviewRentPeriods Action = "leasing.lease.preview_rent_periods"

	ActionLeasePreviewRentAdjustment Action = "leasing.lease.preview_rent_adjustment"
	ActionLeasePreviewRenewal        Action = "leasing.lease.preview_renewal"

	ActionPartyList           Action = "leasing.party.list"
	ActionPartyCreate         Action = "leasing.party.create"
	ActionPartyFindByIdentity Action = "leasing.party.find_by_identity"
	ActionPartyView           Action = "leasing.party.view"
	ActionPartyViewIdentity   Action = "leasing.party.view_identity"
	ActionPartyUpdate         Action = "leasing.party.update"
	ActionPartyDelete         Action = "leasing.party.delete"

	ActionFacilityList    Action = "leasing.facility.list"
	ActionFacilityCreate  Action = "leasing.facility.create"
	ActionProfileView     Action = "platform.profile.view"
	ActionUserList        Action = "platform.user.list"
	ActionUserView        Action = "platform.user.view"
	ActionUserCreate      Action = "platform.user.create"
	ActionUserUpdate      Action = "platform.user.update" // the email and display name
	ActionUserDeactivate  Action = "platform.user.deactivate"
	ActionUserAssignRoles Action = "platform.user.assign_roles"
	ActionRoleList        Action = "platform.role.list"
)

// AuditRule says whether an action's successful executions are audited.
// Every action must state one; there is no default.
type AuditRule int

const (
	// Audited: the action changes state or money, so each success writes an
	// audit entry in the same transaction.
	Audited AuditRule = iota + 1
	// NotAudited: the action writes no audit entry. For use cases this
	// means it only reads.
	NotAudited
)

// Permission is one row of the matrix. A row says who may perform the
// action in exactly one way: a non-empty Roles list, or AllActors. A row
// that sets both, or neither, is malformed: it allows nobody, and a use
// case built on it never runs.
type Permission struct {
	// Roles are the roles allowed to perform the action.
	Roles []Role
	// AllActors allows every logged-in person, whatever roles they hold,
	// including none. It is not a role: it cannot be assigned to anyone or
	// stored in the database.
	AllActors bool
	Audit     AuditRule
}

// saysWhoOnce reports whether the row says who may perform the action in
// exactly one way. The zero Permission, which stands for a missing row,
// does not.
func (p Permission) saysWhoOnce() bool { return p.AllActors != (len(p.Roles) != 0) }

// matrix lists every use case action, who may perform it, and whether it is
// audited. This file is a protected path: changes need the owner's review.
// Exempt and test-only actions do not belong in the production matrix.
//
//exhaustive:ignore
var matrix = map[Action]Permission{
	ActionFacilityRename:     {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionFacilityDeactivate: {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionFacilityRestore:    {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},

	ActionPropertyList:    {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionPropertyView:    {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionPropertyCreate:  {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionPropertyUpdate:  {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionPropertyEnd:     {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionPropertyRestore: {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionPropertyDelete:  {Roles: []Role{RoleAdmin}, Audit: Audited},
	ActionRoomList:        {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionRoomView:        {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionRoomCreate:      {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionRoomUpdate:      {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionRoomDeactivate:  {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionRoomRestore:     {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionRoomDelete:      {Roles: []Role{RoleAdmin}, Audit: Audited},

	ActionWorkbenchList:           {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionLeaseView:               {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionLeaseCreate:             {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionLeaseVoid:               {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionLeaseAdjustRent:         {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionLeaseRenew:              {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionChargeAdjust:            {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionReceiptCreate:           {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionReceiptVoid:             {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionLeasePreviewRentPeriods: {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},

	ActionLeasePreviewRentAdjustment: {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionLeasePreviewRenewal:        {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},

	ActionPartyList:           {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionPartyCreate:         {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionPartyFindByIdentity: {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionPartyView:           {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionPartyViewIdentity:   {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionPartyUpdate:         {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionPartyDelete:         {Roles: []Role{RoleAdmin}, Audit: Audited},

	ActionFacilityList:    {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: NotAudited},
	ActionFacilityCreate:  {Roles: []Role{RoleAdmin, RoleLeasingStaff}, Audit: Audited},
	ActionProfileView:     {AllActors: true, Audit: NotAudited},
	ActionUserList:        {Roles: []Role{RoleAdmin}, Audit: NotAudited},
	ActionUserView:        {Roles: []Role{RoleAdmin}, Audit: NotAudited},
	ActionUserCreate:      {Roles: []Role{RoleAdmin}, Audit: Audited},
	ActionUserUpdate:      {Roles: []Role{RoleAdmin}, Audit: Audited},
	ActionUserDeactivate:  {Roles: []Role{RoleAdmin}, Audit: Audited},
	ActionUserAssignRoles: {Roles: []Role{RoleAdmin}, Audit: Audited},
	ActionRoleList:        {Roles: []Role{RoleAdmin}, Audit: NotAudited},
}

// Exempt operation actions: operations that run without a logged-in actor
// and therefore without a permission check. Every one needs a row in
// exemptions.
const (
	ActionLoginBegin     Action = "platform.login.begin"
	ActionLoginComplete  Action = "platform.login.complete"
	ActionLoginTest      Action = "platform.login.test" // test login double; built only with the testlogin tag
	ActionSessionResolve Action = "platform.session.resolve"
	ActionSessionEnd     Action = "platform.session.end"
	ActionAdminBootstrap Action = "platform.admin.bootstrap"  // grants the first administrator
	ActionUserFirstLogin Action = "platform.user.first_login" // a person an administrator added logs in for the first time

	// Background jobs (docs/adr/0026).
	ActionIdempotencyKeyPurge Action = "platform.idempotency_key.purge" // deletes results past their retention
)

// ExemptKind says why an operation has no permission check.
type ExemptKind string

const (
	// ExemptUnauthenticated: the caller is not logged in, or presents only
	// a session token (logging in, checking a session, logging out).
	ExemptUnauthenticated ExemptKind = "unauthenticated"
	// ExemptSystem: the system acts by itself, e.g. to initialize the
	// installation or to record what a login caused; no person asked for
	// the change.
	ExemptSystem ExemptKind = "system"
)

// Exemption is one operation that runs without a permission check.
type Exemption struct {
	Kind  ExemptKind
	Audit AuditRule
	// Actor is recorded as the audit actor of a system operation, in the
	// form "system:<source>". Empty for unauthenticated operations.
	Actor string
}

// exemptions is the closed list of operations that skip the permission
// check; everything else about them (one transaction, audit by this
// package) is the same as for use cases. Only the platform module may
// build them. Adding a row needs a recorded decision (docs/adr/0011) and
// the owner's review; internal/catalog fails until its own list matches.
//
//exhaustive:ignore
var exemptions = map[Action]Exemption{
	ActionLoginBegin:     {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionLoginComplete:  {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionLoginTest:      {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionSessionResolve: {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionSessionEnd:     {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionAdminBootstrap: {Kind: ExemptSystem, Audit: Audited, Actor: "system:bootstrap"},
	ActionUserFirstLogin: {Kind: ExemptSystem, Audit: Audited, Actor: "system:login"},

	ActionIdempotencyKeyPurge: {Kind: ExemptSystem, Audit: NotAudited, Actor: "system:jobs"},
}

// Allowed reports whether actor may perform action: the action's row is
// AllActors, or lists one of the actor's roles. An actor without a UserID
// is not logged in and may perform nothing. A missing or malformed row
// (both Roles and AllActors, or neither) allows nobody.
func Allowed(actor Actor, action Action) bool {
	if actor.UserID == "" {
		return false
	}
	p := matrix[action]
	if !p.saysWhoOnce() {
		return false
	}
	if p.AllActors {
		return true
	}
	for _, r := range p.Roles {
		if slices.Contains(actor.Roles, r) {
			return true
		}
	}
	return false
}

// AllowedActions lists the actions actor may perform, sorted.
func AllowedActions(actor Actor) []Action {
	var out []Action
	for a := range matrix {
		if Allowed(actor, a) {
			out = append(out, a)
		}
	}
	slices.Sort(out)
	return out
}

// Roles returns every role that can be assigned.
func Roles() []Role { return slices.Clone(roles) }

// Matrix returns a copy of the permission matrix for tests and generated
// documents.
func Matrix() map[Action]Permission {
	out := make(map[Action]Permission, len(matrix))
	for a, p := range matrix {
		p.Roles = slices.Clone(p.Roles)
		out[a] = p
	}
	return out
}

// Exemptions returns a copy of the list of exempt operations for tests and
// generated documents.
func Exemptions() map[Action]Exemption { return maps.Clone(exemptions) }
