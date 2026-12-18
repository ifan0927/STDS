package usecase

// Rows that exist only in this package's tests, so the tests can build
// operations of every kind without touching the real matrix.
const (
	RoleTestClerk Role = "test_clerk"

	ActionTestRead   Action = "platform.test.read"
	ActionTestWrite  Action = "platform.test.write"
	ActionTestNoRule Action = "platform.test.no_rule" // declares no AuditRule
	ActionTestOwn    Action = "platform.test.own"     // open to every logged-in actor

	// Malformed rows: they do not say who may perform the action in
	// exactly one way.
	ActionTestBothWho Action = "platform.test.both_who" // sets Roles and AllActors
	ActionTestNoWho   Action = "platform.test.no_who"   // sets neither

	ActionTestExempt Action = "platform.test.exempt"
	ActionTestSystem Action = "platform.test.system"
)

func init() {
	roles = append(roles, RoleTestClerk)
	matrix[ActionTestRead] = Permission{Roles: []Role{RoleAdmin, RoleTestClerk}, Audit: NotAudited}
	matrix[ActionTestWrite] = Permission{Roles: []Role{RoleAdmin}, Audit: Audited}
	matrix[ActionTestNoRule] = Permission{Roles: []Role{RoleAdmin}}
	matrix[ActionTestOwn] = Permission{AllActors: true, Audit: NotAudited}
	matrix[ActionTestBothWho] = Permission{Roles: []Role{RoleAdmin}, AllActors: true, Audit: NotAudited}
	matrix[ActionTestNoWho] = Permission{Audit: NotAudited}
	exemptions[ActionTestExempt] = Exemption{Kind: ExemptUnauthenticated, Audit: NotAudited}
	exemptions[ActionTestSystem] = Exemption{Kind: ExemptSystem, Audit: Audited, Actor: "system:test"}
}
