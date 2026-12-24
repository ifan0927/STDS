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

type sampleParties struct{}

func (sampleParties) ListParties(context.Context, leasing.PartyFilter) (leasing.PartyPage, error) {
	item := leasing.Party{ID: activeID, Name: "三和", Category: "company", Phones: []string{"02-2345-6789"}}
	return leasing.PartyPage{Items: []leasing.Party{item}, Total: 1}, nil
}

func TestPartyListPermissionAndMe(t *testing.T) {
	const action = "leasing.party.list"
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

const partyBody = `{"category":"person","name":"王明","phones":[]}`

func createParty(actor, key, body string) contractRequest {
	return contractRequest{method: "POST", path: "/parties", actor: actor, idempotencyKey: key, body: body}
}

func TestLEASE_004_CreatePartyPermissionAndMe(t *testing.T) {
	const action = "leasing.party.create"
	if usecase.Matrix()[action].Audit != usecase.Audited {
		t.Errorf("%s must be audited", action)
	}
	s := newContractServer(t)
	for _, tc := range []struct {
		role usecase.Role
		want bool
	}{
		{usecase.RoleLeasingStaff, true},
		{usecase.RoleAdmin, true},
		{usecase.RoleScrivenerStaff, false},
	} {
		actor := usecase.Actor{UserID: activeID, Roles: []usecase.Role{tc.role}}
		if usecase.Allowed(actor, action) != tc.want {
			t.Errorf("matrix: %s for %s, want allowed = %t", action, tc.role, tc.want)
		}
		_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: activeID + ":" + string(tc.role)})
		var me apigen.Me
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil || slices.Contains(me.AllowedActions, action) != tc.want {
			t.Errorf("/me as %s = %d %s, want %s present = %t", tc.role, rec.Code, rec.Body, action, tc.want)
		}
	}
}

func TestLEASE_005_CreatePartyFieldErrors(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, tc := range []struct {
		body string
		want []string
	}{
		{`{"category":"person","name":"王明","phones":["9"," 　","8"]}`, []string{"phones[1]"}},
		{`{"category":"company","name":"三和","phones":["1","2","3","4","5","6"]}`, []string{"phones"}},
		{`{"category":"person","name":"王明","phones":["123456789012345678901"]}`, []string{"phones[0]"}},
		{`{"category":"other","name":"　 ","phones":["9","","4","-#","2x"]}`,
			[]string{"category", "name", "phones[1]", "phones[3]", "phones[4]"}},
	} {
		req, rec := s.send(createParty(asStaff, "invalid", tc.body))
		if rec.Code != 422 {
			t.Errorf("%s: got %d %s, want 422", tc.body, rec.Code, rec.Body)
			continue
		}
		c.validate(t, req, rec)
		p := decodeProblem(t, rec)
		var fields []string
		if p.Errors != nil {
			for _, e := range *p.Errors {
				fields = append(fields, e.Field)
			}
		}
		slices.Sort(fields)
		if !slices.Equal(fields, tc.want) {
			t.Errorf("%s: got %s, want errors on %v", tc.body, rec.Body, tc.want)
		}
	}
}
