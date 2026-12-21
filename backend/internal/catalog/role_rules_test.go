package catalog_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

// staffModules lists, for every role other than admin, the modules whose
// actions the role may perform (docs/adr/0015 and docs/adr/0028). A role
// without an entry may appear in no matrix row.
//
//exhaustive:ignore
var staffModules = map[usecase.Role][]string{
	usecase.RoleScrivenerStaff: {"scrivener"},
	usecase.RoleLeasingStaff:   {"leasing"},
}

// adminOnlyVerbs are the verbs that lose data or rewrite links between
// records: only an administrator may perform them.
var adminOnlyVerbs = []string{"delete", "merge"}

// roleRuleViolations checks one matrix row against the role rules of
// docs/adr/0015 and docs/adr/0028 and returns every rule it breaks.
// The action must be "<module>.<resource>.<verb>".
func roleRuleViolations(action usecase.Action, p usecase.Permission) []string {
	parts := strings.Split(string(action), ".")
	module, verb := parts[0], parts[len(parts)-1]
	ownData := strings.HasPrefix(string(action), "platform.profile.")
	staff := slices.DeleteFunc(slices.Clone(p.Roles), func(r usecase.Role) bool { return r == usecase.RoleAdmin })

	var out []string
	report := func(format string, args ...any) {
		out = append(out, fmt.Sprintf("action %s: ", action)+fmt.Sprintf(format, args...))
	}

	if module == "billing" {
		report("the billing module holds no actions")
	}
	// admin may perform every action.
	if !p.AllActors && !slices.Contains(p.Roles, usecase.RoleAdmin) {
		report("admin must be able to perform every action")
	}
	// Staff roles stay inside their own modules.
	for _, r := range staff {
		if !slices.Contains(staffModules[r], module) {
			report("role %s may not perform actions of module %s, only of %v", r, module, staffModules[r])
		}
	}
	// Deleting and merging are for admin only.
	if slices.Contains(adminOnlyVerbs, verb) && (p.AllActors || len(staff) != 0) {
		report("verb %s is for admin only, got Roles=%v AllActors=%v", verb, p.Roles, p.AllActors)
	}
	// Platform administration is for admin only; a person's own data is the
	// exception, and it is open to everyone through AllActors.
	if module == "platform" && !p.AllActors && len(staff) != 0 {
		report("platform actions are for admin only, got %v", staff)
	}
	// AllActors is only for a person's own data.
	if p.AllActors && !ownData {
		report("AllActors is only for platform.profile.* actions")
	}
	return out
}

// TestRoleRules checks every row of the real matrix.
func TestRoleRules(t *testing.T) {
	for action, p := range usecase.Matrix() {
		for _, v := range roleRuleViolations(action, p) {
			t.Error(v)
		}
	}
}

// Sample rows: each rule has a row that breaks it and rows it must accept.
// They keep the rules honest while the real matrix has few rows: a rule
// that stops reporting fails here.
var (
	adminRole     = []usecase.Role{usecase.RoleAdmin}
	withScrivener = []usecase.Role{usecase.RoleAdmin, usecase.RoleScrivenerStaff}
	withLeasing   = []usecase.Role{usecase.RoleAdmin, usecase.RoleLeasingStaff}
	everyRole     = []usecase.Role{usecase.RoleAdmin, usecase.RoleScrivenerStaff, usecase.RoleLeasingStaff}
)

var roleRuleSamples = []struct {
	name   string
	action usecase.Action
	row    usecase.Permission
	want   []string // each must be part of some finding; none means the row is valid
}{
	// admin may perform every action.
	{"admin only", "scrivener.case.create", usecase.Permission{Roles: adminRole}, nil},
	{
		"staff without admin", "scrivener.case.create",
		usecase.Permission{Roles: []usecase.Role{usecase.RoleScrivenerStaff}},
		[]string{"admin must be able to perform every action"},
	},
	{
		"no actors at all", "scrivener.case.create", usecase.Permission{},
		[]string{"admin must be able to perform every action"},
	},

	// Staff roles stay inside their own modules.
	{"scrivener staff in scrivener", "scrivener.case.void", usecase.Permission{Roles: withScrivener}, nil},
	{"leasing staff in leasing", "leasing.contract.cancel", usecase.Permission{Roles: withLeasing}, nil},
	{
		"scrivener staff in leasing", "leasing.contract.view", usecase.Permission{Roles: withScrivener},
		[]string{"role scrivener_staff may not perform actions of module leasing"},
	},
	{
		"leasing staff in scrivener", "scrivener.case.view", usecase.Permission{Roles: withLeasing},
		[]string{"role leasing_staff may not perform actions of module scrivener"},
	},
	{
		"role without a module list", "leasing.contract.view",
		usecase.Permission{Roles: []usecase.Role{usecase.RoleAdmin, "auditor"}},
		[]string{"role auditor may not perform actions of module leasing"},
	},

	// The billing module holds no actions.
	{
		"both staff roles in billing", "billing.invoice.void", usecase.Permission{Roles: everyRole},
		[]string{
			"role scrivener_staff may not perform actions of module billing",
			"role leasing_staff may not perform actions of module billing",
			"the billing module holds no actions",
		},
	},
	{
		"admin only in billing", "billing.invoice.view", usecase.Permission{Roles: adminRole},
		[]string{"the billing module holds no actions"},
	},
	{
		"everyone in billing", "billing.invoice.view", usecase.Permission{AllActors: true},
		[]string{"the billing module holds no actions", "AllActors is only for platform.profile.* actions"},
	},
	{"billing as a resource", "leasing.billing.view", usecase.Permission{Roles: withLeasing}, nil},

	// Deleting and merging are for admin only.
	{"admin deletes", "scrivener.party.delete", usecase.Permission{Roles: adminRole}, nil},
	{"admin merges", "leasing.party.merge", usecase.Permission{Roles: adminRole}, nil},
	{
		"staff deletes in their own module", "scrivener.party.delete", usecase.Permission{Roles: withScrivener},
		[]string{"verb delete is for admin only"},
	},
	{
		"staff merges in their own module", "leasing.party.merge", usecase.Permission{Roles: withLeasing},
		[]string{"verb merge is for admin only"},
	},
	{
		"everyone deletes their own data", "platform.profile.delete", usecase.Permission{AllActors: true},
		[]string{"verb delete is for admin only"},
	},

	// Platform administration is for admin only.
	{"admin manages users", "platform.user.deactivate", usecase.Permission{Roles: adminRole}, nil},
	{
		"staff manages users", "platform.user.deactivate", usecase.Permission{Roles: withScrivener},
		[]string{"platform actions are for admin only", "role scrivener_staff may not perform actions of module platform"},
	},

	// AllActors is only for a person's own data.
	{"everyone views their own profile", "platform.profile.view", usecase.Permission{AllActors: true}, nil},
	{
		"everyone reads the audit log", "platform.audit.view", usecase.Permission{AllActors: true},
		[]string{"AllActors is only for platform.profile.* actions"},
	},
	{
		"everyone views a business record", "leasing.contract.view", usecase.Permission{AllActors: true},
		[]string{"AllActors is only for platform.profile.* actions"},
	},
}

func TestRoleRuleSamples(t *testing.T) {
	for _, s := range roleRuleSamples {
		t.Run(s.name, func(t *testing.T) {
			got := roleRuleViolations(s.action, s.row)
			if len(s.want) == 0 {
				if len(got) != 0 {
					t.Errorf("valid row reported:\n%s", strings.Join(got, "\n"))
				}
				return
			}
			for _, want := range s.want {
				if !strings.Contains(strings.Join(got, "\n"), want) {
					t.Errorf("no finding contains %q; findings:\n%s", want, strings.Join(got, "\n"))
				}
			}
			if len(got) != len(s.want) {
				t.Errorf("got %d findings, want %d (each sample breaks only the rules it names):\n%s", len(got), len(s.want), strings.Join(got, "\n"))
			}
		})
	}
}
