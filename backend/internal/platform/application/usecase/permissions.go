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

// Roles. The business role list is not decided yet; admin is the bootstrap
// role for system administration.
const (
	RoleAdmin Role = "admin"
)

// roles lists every role that can be assigned. The matrix may only name
// roles listed here.
var roles = []Role{RoleAdmin}

// Use case actions: every one needs a row in the matrix.
const (
	ActionProfileView Action = "platform.profile.view"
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

// Permission is one row of the matrix.
type Permission struct {
	Roles []Role // roles allowed to perform the action
	Audit AuditRule
}

// matrix lists every use case action, who may perform it, and whether it is
// audited. This file is a protected path: changes need the owner's review.
var matrix = map[Action]Permission{
	ActionProfileView: {Roles: []Role{RoleAdmin}, Audit: NotAudited},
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
	ActionAdminBootstrap Action = "platform.admin.bootstrap" // grants the first administrator
)

// ExemptKind says why an operation has no permission check.
type ExemptKind string

const (
	// ExemptUnauthenticated: the caller is not logged in, or presents only
	// a session token (logging in, checking a session, logging out).
	ExemptUnauthenticated ExemptKind = "unauthenticated"
	// ExemptSystem: the system acts by itself to initialize the
	// installation; no person asked for the change.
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
var exemptions = map[Action]Exemption{
	ActionLoginBegin:     {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionLoginComplete:  {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionLoginTest:      {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionSessionResolve: {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionSessionEnd:     {Kind: ExemptUnauthenticated, Audit: NotAudited},
	ActionAdminBootstrap: {Kind: ExemptSystem, Audit: Audited, Actor: "system:bootstrap"},
}

// Allowed reports whether any of roles may perform action.
func Allowed(roles []Role, action Action) bool {
	for _, r := range matrix[action].Roles {
		if slices.Contains(roles, r) {
			return true
		}
	}
	return false
}

// AllowedActions lists the actions roles may perform, sorted.
func AllowedActions(roles []Role) []Action {
	var out []Action
	for a := range matrix {
		if Allowed(roles, a) {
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
		out[a] = Permission{Roles: slices.Clone(p.Roles), Audit: p.Audit}
	}
	return out
}

// Exemptions returns a copy of the list of exempt operations for tests and
// generated documents.
func Exemptions() map[Action]Exemption { return maps.Clone(exemptions) }
