//go:build integration

package server_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_004_SameNameAndNoPhones(t *testing.T) {
	_, s := partyTestServer(t)
	var ids []string
	for _, key := range []string{"party-first", "party-second"} {
		_, rec := s.send(createParty(asStaff, key, partyBody))
		var item apigen.Party
		if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Name != "王明" ||
			item.Category != "person" || item.Phones == nil || len(item.Phones) != 0 {
			t.Fatalf("%s: got %d %s, want person without phones", key, rec.Code, rec.Body)
		}
		ids = append(ids, item.Id.String())
	}
	page := partyList(t, s, "", 2, "王明", "王明")
	slices.Sort(ids)
	if ids[0] == ids[1] {
		t.Fatalf("same name returned the same ID %s", ids[0])
	}
	for i, item := range page.Items {
		if item.Id.String() != ids[i] || item.Category != "person" || len(item.Phones) != 0 {
			t.Errorf("stored party %d = %+v, want person %s without phones", i, item, ids[i])
		}
	}
}

func TestLEASE_005_StoredPhonesAndReplay(t *testing.T) {
	tx, s := partyTestServer(t)
	name := strings.Repeat("名", 50)
	longest := strings.Repeat("9", 20)
	body := `{"category":"company","name":" 　` + name + `　 ","phones":[" 　` + longest + `　 ","　02-123#4 ","0","02-123#4","8"]}`
	want := []string{longest, "02-123#4", "0", "02-123#4", "8"}
	r := createParty(asAdmin, "party-phones", body)
	_, rec := s.send(r)
	var item apigen.Party
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Name != name ||
		item.Category != "company" || !slices.Equal(item.Phones, want) {
		t.Fatalf("create = %d %s, want company %q with %q", rec.Code, rec.Body, name, want)
	}
	_, again := s.send(r)
	if again.Code != 201 || again.Body.String() != rec.Body.String() {
		t.Errorf("replay = %d %s, want 201 %s", again.Code, again.Body, rec.Body)
	}
	stored := partyList(t, s, "", 1, name).Items[0]
	if stored.Id != item.Id || stored.Category != "company" || !slices.Equal(stored.Phones, want) {
		t.Errorf("stored party = %+v, want company %s with %q", stored, item.Id, want)
	}
	var n int
	err := tx.QueryRow(t.Context(), `SELECT count(*) FROM platform_audit_log
		WHERE actor_id = $1 AND action = 'leasing.party.create'
		AND target_type = 'party' AND target_id = $2`, adminID, item.Id.String()).Scan(&n)
	if err != nil || n != 1 {
		t.Errorf("matching audit entries after replay = %d, %v, want 1", n, err)
	}
}

func TestLEASE_005_SecondPhoneFailureRollsBackParty(t *testing.T) {
	ctx := t.Context()
	tx, s := partyTestServer(t)
	// Sequence advances survive savepoint rollback. Fail only the second insert
	// and verify that both rows reached PostgreSQL before retrying the same key.
	_, err := tx.Exec(ctx, `CREATE SEQUENCE party_phone_attempt;
		ALTER TABLE leasing_party_phone ADD CONSTRAINT fail_second_phone
		CHECK (nextval('party_phone_attempt') <> 2)`)
	if err != nil {
		t.Fatal(err)
	}
	r := createParty(asStaff, "party-retry", `{"category":"person","name":"王明","phones":["9","1"]}`)
	_, rec := s.send(r)
	if rec.Code != 500 {
		t.Fatalf("second insert failure = %d %s, want 500", rec.Code, rec.Body)
	}
	var attempts, parties, phones, audits, keys int
	err = tx.QueryRow(ctx, `SELECT last_value, (SELECT count(*) FROM leasing_party),
		(SELECT count(*) FROM leasing_party_phone),
		(SELECT count(*) FROM platform_audit_log WHERE action = 'leasing.party.create'),
		(SELECT count(*) FROM platform_idempotency_key WHERE action = 'leasing.party.create')
		FROM party_phone_attempt`).Scan(&attempts, &parties, &phones, &audits, &keys)
	if err != nil || attempts != 2 || parties != 0 || phones != 0 || audits != 0 || keys != 0 {
		t.Fatalf("attempts=%d parties=%d phones=%d audits=%d keys=%d err=%v", attempts, parties, phones, audits, keys, err)
	}
	_, retry := s.send(r)
	if retry.Code != 201 {
		t.Fatalf("retry = %d %s, want 201", retry.Code, retry.Body)
	}
	if got := partyList(t, s, "", 1, "王明").Items[0].Phones; !slices.Equal(got, []string{"9", "1"}) {
		t.Errorf("stored phones after retry = %q, want [9 1]", got)
	}
}
