package usecase

// Rows that exist only in this package's tests, so the tests can build
// operations of every kind without touching the real matrix.
const (
	RoleTestClerk Role = "test_clerk"

	ActionTestRead   Action = "platform.test.read"
	ActionTestWrite  Action = "platform.test.write"
	ActionTestNoRule Action = "platform.test.no_rule" // declares no AuditRule

	ActionTestExempt Action = "platform.test.exempt"
	ActionTestSystem Action = "platform.test.system"
)

func init() {
	roles = append(roles, RoleTestClerk)
	matrix[ActionTestRead] = Permission{Roles: []Role{RoleAdmin, RoleTestClerk}, Audit: NotAudited}
	matrix[ActionTestWrite] = Permission{Roles: []Role{RoleAdmin}, Audit: Audited}
	matrix[ActionTestNoRule] = Permission{Roles: []Role{RoleAdmin}}
	exemptions[ActionTestExempt] = Exemption{Kind: ExemptUnauthenticated, Audit: NotAudited}
	exemptions[ActionTestSystem] = Exemption{Kind: ExemptSystem, Audit: Audited, Actor: "system:test"}
}
