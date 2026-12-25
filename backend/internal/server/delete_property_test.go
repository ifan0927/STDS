package server_test

import (
	"context"
	"slices"
	"testing"

	"stds/backend/internal/platform/application/usecase"
)

func (sampleProperties) DeleteProperty(context.Context, string) error {
	return nil
}

func deleteProperty(actor, id string) contractRequest {
	return contractRequest{method: "DELETE", path: "/properties/" + id, actor: actor}
}

func TestLEASE_015_DeletePropertyPermission(t *testing.T) {
	const action = "leasing.property.delete"
	row, ok := usecase.Matrix()[action]
	if !ok || row.AllActors || !slices.Equal(row.Roles, []usecase.Role{usecase.RoleAdmin}) || row.Audit != usecase.Audited {
		t.Errorf("%s = %+v, want an audited admin-only action", action, row)
	}
}
