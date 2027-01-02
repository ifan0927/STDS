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

// TestPermissionMatrixIsWellFormed checks the matrix on its own: every
// action says who may perform it in exactly one way (declared roles, or
// AllActors) and declares an explicit audit rule.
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
		if p.AllActors == (len(p.Roles) != 0) {
			t.Errorf("action %s: must set exactly one of Roles (non-empty) and AllActors, got Roles=%v AllActors=%v",
				action, p.Roles, p.AllActors)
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
// actors the matrix names: the listed roles, or every logged-in actor for
// an AllActors row. The actors come from the declared role list plus a
// role that appears nowhere, not from the matrix rows; an actor who is not
// logged in is refused whatever the row says. It also checks that each
// action has exactly one use case, audited as the matrix declares.
func TestPermissionMatrix(t *testing.T) {
	matrix := usecase.Matrix()
	candidates := append(usecase.Roles(), "role_in_no_matrix_row")
	probes := map[string]func(context.Context, usecase.Descriptor, usecase.Actor) error{
		"Execute": usecase.Probe, "ExecuteIdempotent": usecase.ProbeIdempotent,
	}

	built := make(map[usecase.Action]bool)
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
			for _, roles := range [][]usecase.Role{nil, usecase.Roles()} {
				if err := probe(context.Background(), d, usecase.Actor{Roles: roles}); !isCode(err, domain.ErrUnauthenticated) {
					t.Errorf("use case %s, %s: actor without a UserID and roles %v got %v, want unauthenticated", d.Action, name, roles, err)
				}
			}
			err := probe(context.Background(), d, usecase.Actor{UserID: "nobody"})
			switch want := p.AllActors; {
			case want && !errors.Is(err, usecase.ErrProbeReachedTx):
				t.Errorf("use case %s, %s: actor without roles got %v, want allowed", d.Action, name, err)
			case !want && !isCode(err, domain.ErrForbidden):
				t.Errorf("use case %s, %s: actor without roles got %v, want forbidden", d.Action, name, err)
			}
			for _, r := range candidates {
				err := probe(context.Background(), d, usecase.Actor{UserID: "u", Roles: []usecase.Role{r}})
				switch want := p.AllActors || slices.Contains(p.Roles, r); {
				case want && !errors.Is(err, usecase.ErrProbeReachedTx):
					t.Errorf("use case %s, %s, role %s: got %v, want allowed", d.Action, name, r, err)
				case !want && !isCode(err, domain.ErrForbidden):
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
	t.Run("LEASE-048 save renewal", func(t *testing.T) {
		const action = "leasing.lease.renew"
		p := matrix[action]
		if !built[action] || p.AllActors || p.Audit != usecase.Audited || len(p.Roles) != 2 ||
			!slices.Contains(p.Roles, usecase.RoleAdmin) || !slices.Contains(p.Roles, usecase.RoleLeasingStaff) {
			t.Errorf("%s = %+v, want audited renewal for admin and leasing staff only", action, p)
		}
	})
	for _, tc := range []struct {
		name   string
		action usecase.Action
	}{
		{"LEASE-047 adjust rent preview", "leasing.lease.preview_rent_adjustment"},
		{"LEASE-048 renewal preview", "leasing.lease.preview_renewal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := matrix[tc.action]
			if !built[tc.action] || p.AllActors || p.Audit != usecase.NotAudited || len(p.Roles) != 2 ||
				!slices.Contains(p.Roles, usecase.RoleAdmin) || !slices.Contains(p.Roles, usecase.RoleLeasingStaff) {
				t.Errorf("%s = %+v, want an unaudited preview for admin and leasing staff only", tc.action, p)
			}
		})
	}
}

// isCode reports whether err is exactly one domain error with code.
func isCode(err error, code domain.Code) bool {
	errs := domain.AsErrors(err)
	return len(errs) == 1 && errs[0].Code == code
}

func TestLEASE_032_RentPreviewPermission(t *testing.T) {
	const action usecase.Action = "leasing.lease.preview_rent_periods"
	p, ok := usecase.Matrix()[action]
	if !ok || p.AllActors || p.Audit != usecase.NotAudited || len(p.Roles) != 2 ||
		!slices.Contains(p.Roles, usecase.RoleAdmin) || !slices.Contains(p.Roles, usecase.RoleLeasingStaff) {
		t.Errorf("%s = %+v, want an unaudited read for admin and leasing_staff only", action, p)
	}
}

func TestLEASE_026_FindPartyByIdentityPermission(t *testing.T) {
	const action usecase.Action = "leasing.party.find_by_identity"
	matrix := usecase.Matrix()
	find, ok := matrix[action]
	view := matrix[usecase.ActionPartyView]
	if !ok || find.Audit != usecase.NotAudited || find.AllActors != view.AllActors ||
		len(find.Roles) != len(view.Roles) {
		t.Fatalf("%s = %+v, want an unaudited read with view roles %v", action, find, view.Roles)
	}
	for _, role := range view.Roles {
		if !slices.Contains(find.Roles, role) {
			t.Errorf("%s missing view role %s", action, role)
		}
	}
}
