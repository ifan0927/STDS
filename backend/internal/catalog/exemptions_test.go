package catalog_test

import (
	"maps"
	"strings"
	"testing"

	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

// approvedExemptions is this package's own copy of the operations that run
// without a permission check (docs/adr/0011). It must be edited by hand
// whenever usecase's list changes, so an exemption cannot be added by
// touching one file only. Do not add a row without a recorded decision.
//
//exhaustive:ignore
var approvedExemptions = map[usecase.Action]usecase.Exemption{
	// A person who is not logged in yet, or who presents a session token.
	usecase.ActionLoginBegin:     {Kind: usecase.ExemptUnauthenticated, Audit: usecase.NotAudited},
	usecase.ActionLoginComplete:  {Kind: usecase.ExemptUnauthenticated, Audit: usecase.NotAudited},
	usecase.ActionSessionResolve: {Kind: usecase.ExemptUnauthenticated, Audit: usecase.NotAudited},
	usecase.ActionSessionEnd:     {Kind: usecase.ExemptUnauthenticated, Audit: usecase.NotAudited},
	// The test login double; built only with the testlogin tag.
	usecase.ActionLoginTest: {Kind: usecase.ExemptUnauthenticated, Audit: usecase.NotAudited},
	// System initialization: the first administrator.
	usecase.ActionAdminBootstrap: {Kind: usecase.ExemptSystem, Audit: usecase.Audited, Actor: "system:bootstrap"},
	// The first login of a person an administrator added, recorded by the
	// login.
	usecase.ActionUserFirstLogin: {Kind: usecase.ExemptSystem, Audit: usecase.Audited, Actor: "system:login"},
	// Background jobs; this one only deletes expired technical records
	// (docs/adr/0026).
	usecase.ActionIdempotencyKeyPurge: {Kind: usecase.ExemptSystem, Audit: usecase.NotAudited, Actor: "system:jobs"},
}

func TestExemptionsAreTheApprovedList(t *testing.T) {
	declared := usecase.Exemptions()
	if maps.Equal(declared, approvedExemptions) {
		return
	}
	for action, x := range declared {
		if want, ok := approvedExemptions[action]; !ok {
			t.Errorf("%s is exempt from the permission check but not approved here", action)
		} else if x != want {
			t.Errorf("%s is declared as %+v, approved as %+v", action, x, want)
		}
	}
	for action := range approvedExemptions {
		if _, ok := declared[action]; !ok {
			t.Errorf("%s is approved here but no longer declared; remove it", action)
		}
	}
}

func TestExemptionsAreWellFormed(t *testing.T) {
	for action, x := range usecase.Exemptions() {
		if !strings.HasPrefix(string(action), "platform.") || !actionID.MatchString(string(action)) {
			t.Errorf("%s: only the platform module has exempt operations, named platform.<resource>.<verb>", action)
		}
		if !validAuditRule(x.Audit) {
			t.Errorf("%s: must declare Audited or NotAudited", action)
		}
		source, isSystemActor := strings.CutPrefix(x.Actor, "system:")
		switch x.Kind {
		case usecase.ExemptSystem:
			if !isSystemActor || source == "" {
				t.Errorf("%s: a system operation needs the audit actor system:<source>, got %q", action, x.Actor)
			}
		case usecase.ExemptUnauthenticated:
			if x.Actor != "" {
				t.Errorf("%s: an unauthenticated operation has no actor, got %q", action, x.Actor)
			}
			if x.Audit == usecase.Audited {
				t.Errorf("%s: an audited operation needs an actor to record; an unauthenticated one has none", action)
			}
		default:
			t.Errorf("%s: unknown kind %q", action, x.Kind)
		}
	}
}

// Every declared exemption is built exactly once, as declared, and nothing
// else is built as exempt. The test login double exists only in builds
// with the testlogin tag.
func TestExemptOperationsMatchTheDeclaredList(t *testing.T) {
	want := usecase.Exemptions()
	if !platformapp.TestLoginCompiled {
		delete(want, usecase.ActionLoginTest)
	}

	built := make(map[usecase.Action]bool)
	for _, d := range operations().Exempt {
		if built[d.Action] {
			t.Errorf("exempt operation %s is built more than once", d.Action)
		}
		built[d.Action] = true
		x, ok := want[d.Action]
		if !ok {
			t.Errorf("operation %s is built without a permission check but is not a declared exemption for this build", d.Action)
			continue
		}
		if declared := x.Audit == usecase.Audited; d.Audited != declared {
			t.Errorf("exempt operation %s: built audited=%v, declared audited=%v", d.Action, d.Audited, declared)
		}
	}
	for action := range want {
		if !built[action] {
			t.Errorf("declared exemption %s is not built; remove it from the list", action)
		}
	}
}
