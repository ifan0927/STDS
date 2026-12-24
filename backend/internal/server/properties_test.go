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

func TestPropertyQueryReportsAllUnknownFieldsInOrder(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, query := range []string{"?x=b&q=a", "?q=a&x=b"} {
		req, rec := s.send(contractRequest{method: "GET", path: "/properties" + query, actor: asStaff})
		c.validate(t, req, rec)
		if rec.Code != 422 {
			t.Fatalf("%s: got %d %s, want 422", query, rec.Code, rec.Body)
		}
		p := decodeProblem(t, rec)
		if p.Code != "platform.invalid_request" || p.Errors == nil || len(*p.Errors) != 2 ||
			(*p.Errors)[0].Field != "q" || (*p.Errors)[1].Field != "x" {
			t.Errorf("%s: got %s, want invalid request with fields q, x in order", query, rec.Body)
		}
	}
}
