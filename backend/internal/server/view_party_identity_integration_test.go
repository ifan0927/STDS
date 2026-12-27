//go:build integration

package server_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
)

func viewIdentity(actor, id string) contractRequest {
	return contractRequest{method: "GET", path: "/parties/" + id + "/identity-number", actor: actor}
}

func TestLEASE_027_ViewIdentity(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct{ name, actor, viewer, kind, number string }{
		{"leasing_staff", asStaff, activeID, "national_id", "I200001235"},
		{"admin", asAdmin, adminID, "passport", "TEST5"},
		{"resident_permit", asStaff, activeID, "resident_permit", "A800001235"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := partyTestServer(t)
			body := identityBody("person", tc.kind, tc.number)
			item := identityResult(t, s, createParty(asStaff, "view", body), 201)
			ciphertext, lookup := storedIdentity(t, tx, item.ID, tc.kind, tc.number)
			for range 2 {
				var lastID int64
				if err := tx.QueryRow(t.Context(), "SELECT max(id) FROM platform_audit_log").Scan(&lastID); err != nil {
					t.Fatal(err)
				}
				start := time.Now().Truncate(time.Microsecond)
				req, rec := s.send(viewIdentity(tc.actor, item.ID))
				end := time.Now()
				if rec.Code != 200 {
					t.Errorf("view identity = %d, want 200", rec.Code)
				}
				rejectIdentityLeaks(t, req.URL.String()+fmt.Sprint(rec.Header()), tc.number)
				if got := rec.Header().Get("Cache-Control"); got != "no-store" {
					t.Errorf("Cache-Control = %q, want no-store", got)
				}
				var result struct {
					Number  string   `json:"identityNumber"`
					Actions []string `json:"allowedActions"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Number != tc.number ||
					result.Actions == nil || len(result.Actions) != 0 {
					t.Error("want the full identity number and an empty allowedActions array")
				}

				var total, matching int
				var entries string
				err := tx.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (
					WHERE action=$2 AND actor_id=$3 AND target_type='party' AND target_id=$4
					AND occurred_at BETWEEN $5 AND $6), coalesce(json_agg(a)::text, '[]')
					FROM platform_audit_log a WHERE id > $1`,
					lastID, viewIdentityAction, tc.viewer, item.ID, start, end).Scan(&total, &matching, &entries)
				if err != nil || total != 1 || matching != 1 {
					t.Errorf("new audits = %d, matching viewer, time and party = %d, want one each: %v", total, matching, err)
				}
				rejectIdentityLeaks(t, entries, tc.number, item.Display, string(ciphertext), string(lookup))
				c.validate(t, req, rec)
			}
		})
	}
}

func TestLEASE_027_ViewIdentityAuditFailure(t *testing.T) {
	tx, s := partyTestServer(t)
	const number = "TEST1234"
	body := identityBody("person", "passport", number)
	item := identityResult(t, s, createParty(asStaff, "audit-failure", body), 201)
	// Sequence state survives savepoint rollback and proves the insert was attempted.
	_, err := tx.Exec(t.Context(), `CREATE SEQUENCE identity_audit_attempt;
		ALTER TABLE platform_audit_log ADD CONSTRAINT reject_identity_audit
		CHECK (action <> 'leasing.party.view_identity' OR nextval('identity_audit_attempt') < 0) NOT VALID`)
	if err != nil {
		t.Fatal(err)
	}
	req, rec := s.send(viewIdentity(asStaff, item.ID))
	rejectIdentityLeaks(t, rec.Body.String()+fmt.Sprint(rec.Header()), number)
	var attempted bool
	if err := tx.QueryRow(t.Context(), "SELECT is_called FROM identity_audit_attempt").Scan(&attempted); err != nil || !attempted {
		t.Errorf("expected an attempted audit write: %v", err)
	}
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Fatalf("view after audit failure = %d, want 500 platform.internal", rec.Code)
	}
	loadContract(t).validate(t, req, rec)
}

func TestLEASE_027_ViewIdentityForbidden(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct{ name, actor string }{
		{"scrivener_staff", activeID + ":scrivener_staff"},
		{"no_role", pendingID + ":"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, s := partyTestServer(t)
			const number = "A800001235"
			body := identityBody("person", "resident_permit", number)
			item := identityResult(t, s, createParty(asStaff, "forbidden", body), 201)
			req, rec := s.send(viewIdentity(tc.actor, item.ID))
			rejectIdentityLeaks(t, rec.Body.String()+fmt.Sprint(rec.Header()), number)
			if rec.Code != 403 || decodeProblem(t, rec).Code != "platform.forbidden" {
				t.Fatalf("view identity = %d, want 403 platform.forbidden", rec.Code)
			}
			c.validate(t, req, rec)
		})
	}
}

func TestLEASE_027_ViewIdentityNotFound(t *testing.T) {
	_, s := partyTestServer(t)
	c := loadContract(t)
	item := identityResult(t, s, createParty(asStaff, "without-number", partyBody), 201)
	for _, tc := range []struct{ name, id, code, title string }{
		{"missing_party", unknownID, "leasing.party_not_found", ""},
		{"missing_identity", item.ID, "leasing.party_identity_not_found", "此客戶尚未填寫證號"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(viewIdentity(asStaff, tc.id))
			if rec.Code != 404 {
				t.Fatalf("view identity = %d, want 404", rec.Code)
			}
			p := decodeProblem(t, rec)
			if p.Code != tc.code || (tc.title != "" && p.Title != tc.title) {
				t.Errorf("got %s %q, want %s %q", p.Code, p.Title, tc.code, tc.title)
			}
			c.validate(t, req, rec)
		})
	}
}

func TestLEASE_027_ViewIdentityAllowedActions(t *testing.T) {
	for _, role := range []struct{ name, actor string }{{"leasing_staff", asStaff}, {"admin", asAdmin}} {
		t.Run(role.name, func(t *testing.T) {
			actor := role.actor
			_, s := partyTestServer(t)
			var ids []string
			masked := make(map[string]bool)
			check := func(item actionResponse) {
				t.Helper()
				want := partyActionsFor(actor)
				if masked[item.ID] {
					want = append(want, viewIdentityAction)
				}
				slices.Sort(want)
				slices.Sort(item.AllowedActions)
				if !slices.Equal(item.AllowedActions, want) {
					t.Errorf("party %s: allowedActions = %v, want %v", item.ID, item.AllowedActions, want)
				}
			}
			write := func(r contractRequest, status int, id string, expectMasked bool) string {
				t.Helper()
				_, rec := s.send(r)
				var item actionResponse
				if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.ID == "" ||
					(id != "" && id != item.ID) {
					t.Fatalf("%s %s = %d, want %d and the party", r.method, r.path, rec.Code, status)
				}
				masked[item.ID] = expectMasked
				check(item)
				return item.ID
			}
			cases := []struct {
				key, initial  string
				masked        bool
				update        string
				updatedMasked bool
			}{
				{"none", partyBody, false, identityBody("person", "passport", "TEST5678"), true},
				{"company", identityBody("company", "business_id", "00001274"), false,
					identityBody("person", "national_id", "A100001231"), true},
				{"national", identityBody("person", "national_id", "I200001235"), true,
					identityBody("company", "business_id", "00001274"), false},
				{"resident", identityBody("person", "resident_permit", "A800001235"), true,
					identityBody("person", "resident_permit"), true},
				{"passport", identityBody("person", "passport", "TEST5"), true, partyBody, false},
			}
			for _, tc := range cases {
				ids = append(ids, write(createParty(actor, tc.key, tc.initial), 201, "", tc.masked))
			}
			checkListAndViewActions(t, s, actor, "/parties", ids, check)

			// The update response must reflect the new identity, even on a category change.
			for i, tc := range cases {
				write(updateParty(actor, ids[i], tc.update), 200, ids[i], tc.updatedMasked)
			}
			checkListAndViewActions(t, s, actor, "/parties", ids, check)
		})
	}
}
