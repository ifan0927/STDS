//go:build integration

package server_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func checkPartyDetails(t *testing.T, c contract, s contractServer, r contractRequest, status int, want map[string]string) string {
	t.Helper()
	req, rec := s.send(r)
	c.validate(t, req, rec)
	if rec.Code != status {
		t.Fatalf("%s %s = %d %s, want %d", r.method, r.path, rec.Code, rec.Body, status)
	}
	var item map[string]any
	if r.method == "GET" && r.path == "/parties" {
		var page struct{ Items []map[string]any }
		if json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 1 {
			t.Fatalf("want one party, got %s", rec.Body)
		}
		item = page.Items[0]
	} else if err := json.Unmarshal(rec.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"birthDate", "registeredAddress", "occupation", "emergencyContact"} {
		got, present := item[field]
		value, filled := want[field]
		if present != filled || (filled && got != value) {
			t.Errorf("%s %s: %s = %v (present %t), want %q (present %t)", r.method, r.path, field, got, present, value, filled)
		}
	}
	id, ok := item["id"].(string)
	if !ok || id == "" {
		t.Fatal("missing party ID")
	}
	return id
}

func TestLEASE_028_StoredPartyDetails(t *testing.T) {
	tx, s := partyTestServer(t)
	c := loadContract(t)
	raw := map[string]string{
		"birthDate": "2000-02-29", "registeredAddress": " 　測試路一號　 ",
		"occupation": "　 設計師 　", "emergencyContact": " 　家人 000　分機 1　 ",
	}
	want := map[string]string{
		"birthDate": "2000-02-29", "registeredAddress": "測試路一號",
		"occupation": "設計師", "emergencyContact": "家人 000　分機 1",
	}
	create := createParty(asStaff, "details", partyWithDetails(t, "person", raw))
	id := checkPartyDetails(t, c, s, create, 201, want)
	var birth, address, job, contact string
	err := tx.QueryRow(t.Context(), `SELECT birth_date::text, registered_address, occupation, emergency_contact
		FROM leasing_party WHERE id=$1`, id).Scan(&birth, &address, &job, &contact)
	if err != nil || birth != want["birthDate"] || address != want["registeredAddress"] ||
		job != want["occupation"] || contact != want["emergencyContact"] {
		t.Fatalf("stored details = %q %q %q %q, %v, want %v", birth, address, job, contact, err, want)
	}
	view := viewParty(asStaff, id)
	list := contractRequest{method: "GET", path: "/parties", actor: asStaff}
	checkPartyDetails(t, c, s, view, 200, want)
	checkPartyDetails(t, c, s, list, 200, want)

	update := func(details map[string]string) {
		t.Helper()
		put := updateParty(asStaff, id, partyWithDetails(t, "person", details))
		checkPartyDetails(t, c, s, put, 200, details)
		checkPartyDetails(t, c, s, view, 200, details)
	}
	changed := map[string]string{
		"birthDate": "1999-01-01", "registeredAddress": strings.Repeat("址", 100),
		"occupation": strings.Repeat("職", 50), "emergencyContact": strings.Repeat("人", 100),
	}
	update(changed)
	for _, field := range []string{"occupation", "birthDate", "emergencyContact", "registeredAddress"} {
		delete(changed, field)
		update(changed)
	}
	checkPartyDetails(t, c, s, list, 200, nil)
}

func TestLEASE_028_BlankDetailsAndCompanyContact(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct {
		category    string
		input, want map[string]string
	}{
		{"person", map[string]string{"registeredAddress": " 　", "occupation": "　 ", "emergencyContact": " 　 "}, nil},
		{"company", map[string]string{"emergencyContact": "　 總機 000 　"}, map[string]string{"emergencyContact": "總機 000"}},
	} {
		t.Run(tc.category, func(t *testing.T) {
			_, s := partyTestServer(t)
			r := createParty(asStaff, "optional", partyWithDetails(t, tc.category, tc.input))
			id := checkPartyDetails(t, c, s, r, 201, tc.want)
			checkPartyDetails(t, c, s, viewParty(asStaff, id), 200, tc.want)
		})
	}
}

func TestLEASE_028_RequestHashWithoutDetails(t *testing.T) {
	tx, s := partyTestServer(t)
	r := createParty(asStaff, "without-details", partyWithDetails(t, "person", nil))
	checkPartyDetails(t, loadContract(t), s, r, 201, nil)
	var hash string
	err := tx.QueryRow(t.Context(), `SELECT request_hash FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2 AND action='leasing.party.create'`, activeID, r.idempotencyKey).Scan(&hash)
	if err != nil {
		t.Fatal(err)
	}
	const input = `{"Category":"person","Name":"測試","Phones":[]}`
	want := sha256.Sum256([]byte("leasing.party.create\n" + input))
	if hash != hex.EncodeToString(want[:]) {
		t.Error("request hash changed when all four details were omitted")
	}
	for field, value := range map[string]string{
		"birthDate": "2000-02-29", "registeredAddress": "測試路", "occupation": "設計師", "emergencyContact": "家人 000",
	} {
		r.body = partyWithDetails(t, "person", map[string]string{field: value})
		_, rec := s.send(r)
		if rec.Code != 422 || decodeProblem(t, rec).Code != "platform.idempotency_key_reused" {
			t.Errorf("adding %s with the same key: got %d %s", field, rec.Code, rec.Body)
		}
	}
}

func TestLEASE_028_PartyDetailConstraints(t *testing.T) {
	const insert = `INSERT INTO leasing_party(category,name,birth_date,registered_address,occupation,emergency_contact)
		VALUES ($1,'測試',$2::text::date,$3,$4,$5)`
	for _, tc := range []struct {
		name, category               string
		birth, address, job, contact any
	}{
		{"company birthday", "company", "2000-02-29", nil, nil, nil},
		{"company address", "company", nil, "測試路", nil, nil},
		{"company occupation", "company", nil, nil, "設計師", nil},
		{"long address", "person", nil, strings.Repeat("址", 101), nil, nil},
		{"long occupation", "person", nil, nil, strings.Repeat("職", 51), nil},
		{"long contact", "person", nil, nil, nil, strings.Repeat("人", 101)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, _ := partyTestServer(t)
			_, err := tx.Exec(t.Context(), insert, tc.category, tc.birth, tc.address, tc.job, tc.contact)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
				t.Errorf("got %v, want a check constraint violation (23514)", err)
			}
		})
	}
}
