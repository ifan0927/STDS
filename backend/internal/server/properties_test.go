package server_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/application/usecase"
)

type sampleProperties struct{}

func (sampleProperties) ListProperties(context.Context, leasing.PropertyFilter) (leasing.PropertyPage, error) {
	item := leasing.PropertyListItem{
		ID: activeID, DisplayName: "三和", Address: "三和路一號", Status: "managed",
		LandlordID: pendingID, LandlordName: "王明",
	}
	return leasing.PropertyPage{Items: []leasing.PropertyListItem{item}, Total: 1}, nil
}

func TestPropertyListPermissionAndMe(t *testing.T) {
	const action = "leasing.property.list"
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
