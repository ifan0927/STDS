package server_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	"stds/backend/internal/platform/application/usecase"
)

func (sampleProperties) PropertyByID(_ context.Context, id string) (leasing.Property, error) {
	status := domain.Managed
	if id == inactiveID {
		status = domain.Ended
	}
	return leasing.Property{
		ID: id, Name: "三和", Address: "三和路一號", Status: status,
		Landlord: leasing.Party{ID: pendingID, Name: "王明", Category: "person", Phones: []string{"9"}},
	}, nil
}

func (sampleProperties) UpdatePropertyStatus(context.Context, string, domain.PropertyStatus) error {
	return nil
}

func viewProperty(actor, id string) contractRequest {
	return contractRequest{method: "GET", path: "/properties/" + id, actor: actor}
}

func TestViewPropertyPermissionAndMe(t *testing.T) {
	const action = "leasing.property.view"
	if usecase.Matrix()[action].Audit != usecase.NotAudited {
		t.Errorf("%s must be a read", action)
	}
	s := newContractServer(t)
	for _, tc := range []struct {
		actor string
		want  bool
	}{
		{asAdmin, true},
		{asStaff, true},
		{activeID + ":scrivener_staff", false},
		{pendingID + ":", false},
	} {
		_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: tc.actor})
		var me apigen.Me
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil || slices.Contains(me.AllowedActions, action) != tc.want {
			t.Errorf("/me as %s = %d %s, want %s present = %t", tc.actor, rec.Code, rec.Body, action, tc.want)
		}
	}
}
