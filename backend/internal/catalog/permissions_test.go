package catalog_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/catalog"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// TestPermissionMatrix runs every registered use case once per role and
// checks that Execute admits exactly the roles the matrix lists.
func TestPermissionMatrix(t *testing.T) {
	descriptors := catalog.UseCases(&usecase.Deps{Clock: time.Now})
	matrix := usecase.Matrix()

	roles := []usecase.Role{}
	for _, rs := range matrix {
		for _, r := range rs {
			if !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
	}

	covered := map[usecase.Action]bool{}
	for _, d := range descriptors {
		covered[d.Action] = true
		allowedRoles, ok := matrix[d.Action]
		if !ok {
			t.Errorf("use case %s: action is not in the permission matrix", d.Action)
			continue
		}

		if err := usecase.Probe(context.Background(), d, usecase.Actor{UserID: "nobody"}); !isForbidden(err) {
			t.Errorf("use case %s: actor without roles got %v, want forbidden", d.Action, err)
		}
		for _, r := range roles {
			err := usecase.Probe(context.Background(), d, usecase.Actor{UserID: "u", Roles: []usecase.Role{r}})
			switch want := slices.Contains(allowedRoles, r); {
			case want && !errors.Is(err, usecase.ErrProbeReachedTx):
				t.Errorf("use case %s, role %s: got %v, want allowed", d.Action, r, err)
			case !want && !isForbidden(err):
				t.Errorf("use case %s, role %s: got %v, want forbidden", d.Action, r, err)
			}
		}
	}

	for a := range matrix {
		if !covered[a] {
			t.Errorf("matrix action %s has no use case", a)
		}
	}
}

func isForbidden(err error) bool {
	errs := domain.AsErrors(err)
	return len(errs) == 1 && errs[0].Code == domain.ErrForbidden
}
