package server_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/application/usecase"
)

func viewParty(actor, id string) contractRequest {
	return contractRequest{method: "GET", path: "/parties/" + id, actor: actor}
}

func updateParty(actor, id, body string) contractRequest {
	return contractRequest{method: "PUT", path: "/parties/" + id, actor: actor, body: body}
}

func TestLEASE_004_PartyViewAndUpdatePermissions(t *testing.T) {
	for _, op := range []struct {
		action usecase.Action
		audit  usecase.AuditRule
	}{
		{"leasing.party.view", usecase.NotAudited},
		{"leasing.party.update", usecase.Audited},
	} {
		if got := usecase.Matrix()[op.action].Audit; got != op.audit {
			t.Errorf("%s audit = %v, want %v", op.action, got, op.audit)
		}
		for _, tc := range []struct {
			roles []usecase.Role
			want  bool
		}{
			{[]usecase.Role{usecase.RoleAdmin}, true},
			{[]usecase.Role{usecase.RoleLeasingStaff}, true},
			{[]usecase.Role{usecase.RoleScrivenerStaff}, false},
			{nil, false},
		} {
			actor := usecase.Actor{UserID: activeID, Roles: tc.roles}
			if usecase.Allowed(actor, op.action) != tc.want {
				t.Errorf("%s for %v: want allowed = %t", op.action, tc.roles, tc.want)
			}
		}
	}
}

func partyActionsFor(actor string) []string {
	if actor == asAdmin {
		return []string{"leasing.party.update", "leasing.party.delete"}
	}
	return []string{"leasing.party.update"}
}

func wantPartyActions(actor string) func(*testing.T, []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var item apigen.Party
		want := partyActionsFor(actor)
		if json.Unmarshal(body, &item) != nil || !slices.Equal(item.AllowedActions, want) {
			t.Errorf("want allowedActions %v, got %s", want, body)
		}
	}
}

func TestLEASE_004_PartyListAndCreateActions(t *testing.T) {
	for _, actor := range []string{asStaff, asAdmin} {
		t.Run(actor, func(t *testing.T) {
			s := newContractServer(t)
			_, rec := s.send(createParty(actor, "actions", partyBody))
			if rec.Code != 201 {
				t.Fatalf("create = %d %s", rec.Code, rec.Body)
			}
			wantPartyActions(actor)(t, rec.Body.Bytes())
			_, rec = s.send(contractRequest{method: "GET", path: "/parties", actor: actor})
			var page apigen.PartyList
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 1 ||
				!slices.Equal(page.Items[0].AllowedActions, partyActionsFor(actor)) {
				t.Errorf("list = %d %s, want one party with actions %v", rec.Code, rec.Body, partyActionsFor(actor))
			}
		})
	}
}

func TestLEASE_005_UpdatePartyMatchesCreateValidation(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for i, tc := range []struct {
		body string
		want []string
	}{
		{`{"name":"王明","phones":[]}`, []string{"category"}},
		{`{"category":"company","phones":[]}`, []string{"name"}},
		{`{"category":"person","name":"王明"}`, []string{"phones"}},
		{`{"category":"person","name":" 　 ","phones":[]}`, []string{"name"}},
		{`{"category":"company","name":"三\u0000和","phones":[]}`, []string{"name"}},
		{`{"category":"company","name":"` + strings.Repeat("名", 51) + `","phones":[]}`, []string{"name"}},
		{`{"category":"company","name":"三和","phones":["1","2","3","4","5","6"]}`, []string{"phones"}},
		{`{"category":"person","name":"王明","phones":["9"," 　","123456789012345678901"]}`, []string{"phones[1]", "phones[2]"}},
		{`{"category":"other","name":"","phones":["9","","4","-#","2x"]}`, []string{"category", "name", "phones[1]", "phones[3]", "phones[4]"}},
	} {
		t.Run(tc.body, func(t *testing.T) {
			check := func(r contractRequest) string {
				t.Helper()
				req, rec := s.send(r)
				if rec.Code != 422 {
					t.Fatalf("%s: got %d %s, want 422", r.method, rec.Code, rec.Body)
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
					t.Errorf("%s: got %s, want errors on %v", r.method, rec.Body, tc.want)
				}
				return p.Code
			}
			want := check(createParty(asStaff, "invalid"+strconv.Itoa(i), tc.body))
			if got := check(updateParty(asStaff, activeID, tc.body)); got != want {
				t.Errorf("PUT problem code = %s, POST = %s", got, want)
			}
		})
	}
}
