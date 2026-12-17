package catalog_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/catalog"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// operations builds every application service and describes the use cases
// and exempt operations they contain. Nothing is executed, so the services
// need no real dependencies.
func operations() usecase.Registry {
	return catalog.Operations(usecase.NewDeps(nil, nil, nil, time.Now))
}

var (
	// roleCode is the CHECK on platform_user_role.role.
	roleCode = regexp.MustCompile(`^[a-z][a-z_]*$`)
	actionID = regexp.MustCompile(`^(platform|billing|leasing|scrivener)\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
)

func validAuditRule(r usecase.AuditRule) bool { return r == usecase.Audited || r == usecase.NotAudited }

// TestPermissionMatrixIsWellFormed checks the matrix on its own: declared
// roles only, and an explicit audit rule for every action.
func TestPermissionMatrixIsWellFormed(t *testing.T) {
	roles := usecase.Roles()
	if len(roles) == 0 {
		t.Fatal("no roles declared")
	}
	for i, r := range roles {
		if !roleCode.MatchString(string(r)) {
			t.Errorf("role %q: must match %s, the database's rule for role codes", r, roleCode)
		}
		if slices.Contains(roles[:i], r) {
			t.Errorf("role %q declared twice", r)
		}
	}

	matrix, exemptions := usecase.Matrix(), usecase.Exemptions()
	if len(matrix) == 0 {
		t.Fatal("the permission matrix is empty")
	}
	for action, p := range matrix {
		if !actionID.MatchString(string(action)) {
			t.Errorf("action %q: id must be <module>.<resource>.<verb>", action)
		}
		if !validAuditRule(p.Audit) {
			t.Errorf("action %s: must declare Audited or NotAudited", action)
		}
		if len(p.Roles) == 0 {
			t.Errorf("action %s: no role may perform it", action)
		}
		for i, r := range p.Roles {
			if !slices.Contains(roles, r) {
				t.Errorf("action %s: role %q is not a declared role", action, r)
			}
			if slices.Contains(p.Roles[:i], r) {
				t.Errorf("action %s: role %q listed twice", action, r)
			}
		}
		if _, exempt := exemptions[action]; exempt {
			t.Errorf("action %s is both in the matrix and exempt from it", action)
		}
	}
}

// TestPermissionMatrix runs every use case once per kind of actor, through
// Execute and ExecuteIdempotent, and checks that it admits exactly the
// roles the matrix lists. The actors come from the declared role list plus
// a role that appears nowhere, not from the matrix rows. It also checks
// that each action has exactly one use case, audited as the matrix
// declares.
func TestPermissionMatrix(t *testing.T) {
	matrix := usecase.Matrix()
	candidates := append(usecase.Roles(), "role_in_no_matrix_row")
	probes := map[string]func(context.Context, usecase.Descriptor, usecase.Actor) error{
		"Execute": usecase.Probe, "ExecuteIdempotent": usecase.ProbeIdempotent,
	}

	built := map[usecase.Action]bool{}
	for _, d := range operations().UseCases {
		if built[d.Action] {
			t.Errorf("action %s is used by more than one use case; give each use case its own action", d.Action)
		}
		built[d.Action] = true
		p, ok := matrix[d.Action]
		if !ok {
			t.Errorf("use case %s: action is not in the permission matrix", d.Action)
			continue
		}
		if want := p.Audit == usecase.Audited; d.Audited != want {
			t.Errorf("use case %s: built audited=%v, but the matrix declares audited=%v", d.Action, d.Audited, want)
		}

		for name, probe := range probes {
			if err := probe(context.Background(), d, usecase.Actor{UserID: "nobody"}); !isForbidden(err) {
				t.Errorf("use case %s, %s: actor without roles got %v, want forbidden", d.Action, name, err)
			}
			for _, r := range candidates {
				err := probe(context.Background(), d, usecase.Actor{UserID: "u", Roles: []usecase.Role{r}})
				switch want := slices.Contains(p.Roles, r); {
				case want && !errors.Is(err, usecase.ErrProbeReachedTx):
					t.Errorf("use case %s, %s, role %s: got %v, want allowed", d.Action, name, r, err)
				case !want && !isForbidden(err):
					t.Errorf("use case %s, %s, role %s: got %v, want forbidden", d.Action, name, r, err)
				}
			}
		}
	}

	for a := range matrix {
		if !built[a] {
			t.Errorf("matrix action %s has no use case", a)
		}
	}
}

func isForbidden(err error) bool {
	errs := domain.AsErrors(err)
	return len(errs) == 1 && errs[0].Code == domain.ErrForbidden
}
