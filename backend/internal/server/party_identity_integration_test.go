//go:build integration

package server_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/infrastructure/identitynumber"
)

func identityBody(category, kind string, number ...string) string {
	body := fmt.Sprintf(`{"category":%q,"name":"測試","phones":[],"identityType":%q`, category, kind)
	if len(number) > 0 {
		body += fmt.Sprintf(`,"identityNumber":%q`, number[0])
	}
	return body + "}"
}

type identityResponse struct {
	ID      string `json:"id"`
	Type    string `json:"identityType"`
	Display string `json:"identityDisplay"`
}

func identityResult(t *testing.T, s contractServer, r contractRequest, status int) identityResponse {
	t.Helper()
	_, rec := s.send(r)
	var item identityResponse
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.ID == "" ||
		strings.Contains(rec.Body.String(), `"identityNumber"`) {
		t.Fatalf("%s: got %d %s, want %d and a party without identityNumber", r.method, rec.Code, rec.Body, status)
	}
	return item
}

func storedIdentity(t *testing.T, tx pgx.Tx, id, kind, number string) ([]byte, []byte) {
	t.Helper()
	var ciphertext, lookup []byte
	var storedType string
	err := tx.QueryRow(t.Context(), `SELECT identity_type, identity_ciphertext, identity_lookup
		FROM leasing_party WHERE id = $1`, id).Scan(&storedType, &ciphertext, &lookup)
	if err != nil {
		t.Fatal(err)
	}
	p := testIdentityProtector(t)
	plain, err := p.Decrypt(ciphertext)
	if err != nil || plain != number || storedType != kind {
		t.Fatalf("stored type or decrypted normalized number differs: %v", err)
	}
	want, err := p.Lookup(identitynumber.Kind(kind), number)
	if err != nil || !bytes.Equal(lookup, want) {
		t.Fatalf("wrong identity lookup: %v", err)
	}
	return ciphertext, lookup
}

func TestLEASE_027_IdentityDisplay(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct{ category, kind, raw, normalized, display string }{
		{"person", "national_id", "　ｉ２００００１２３５ ", "I200001235", "I20[^A-Za-z0-9]+35"},
		{"person", "national_id", "I200001235", "I200001235", "I20[^A-Za-z0-9]+35"},
		{"person", "resident_permit", "A800001235", "A800001235", "A80[^A-Za-z0-9]+35"},
		{"person", "resident_permit", " ｉd００００１２３７ ", "ID00001237", "ID0[^A-Za-z0-9]+37"},
		{"person", "passport", "test5", "TEST5", "[^A-Za-z0-9]*T5"},
		{"person", "passport", "TEST742", "TEST742", "[^A-Za-z0-9]*42"},
		{"person", "passport", "　ｔｅｓｔ８４２Ｘ ", "TEST842X", "TES[^A-Za-z0-9]+2X"},
		{"company", "business_id", "００００１２７４", "00001274", "00001274"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			tx, s := partyTestServer(t)
			body := identityBody(tc.category, tc.kind, tc.raw)
			var first identityResponse
			check := func(r contractRequest, status int) {
				t.Helper()
				req, rec := s.send(r)
				c.validate(t, req, rec)
				if rec.Code != status || strings.Contains(rec.Body.String(), `"identityNumber"`) ||
					(tc.kind != "business_id" && strings.Contains(rec.Body.String(), tc.normalized)) {
					t.Fatalf("%s %s: unexpected response %d %s", r.method, r.path, rec.Code, rec.Body)
				}
				var item identityResponse
				if r.method == "GET" && r.path == "/parties" {
					var page struct{ Items []identityResponse }
					if json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 1 {
						t.Fatalf("want one party, got %s", rec.Body)
					}
					item = page.Items[0]
				} else if err := json.Unmarshal(rec.Body.Bytes(), &item); err != nil {
					t.Fatal(err)
				}
				if item.ID == "" || item.Type != tc.kind || !regexp.MustCompile("^"+tc.display+"$").MatchString(item.Display) {
					t.Fatalf("unexpected identity display: %+v", item)
				}
				if status == 201 {
					first = item
				} else if item != first {
					t.Errorf("got %+v, want %+v", item, first)
				}
			}
			check(createParty(asStaff, "display", body), 201)
			storedIdentity(t, tx, first.ID, tc.kind, tc.normalized)
			check(updateParty(asAdmin, first.ID, identityBody(tc.category, tc.kind, tc.normalized)), 200)
			storedIdentity(t, tx, first.ID, tc.kind, tc.normalized)
			check(viewParty(asStaff, first.ID), 200)
			check(contractRequest{method: "GET", path: "/parties", actor: asStaff}, 200)
		})
	}
}

var identityTaken = apigen.FieldError{Field: "identityNumber", Code: "leasing.party_identity_taken", Message: "此證號已有客戶"}

func wantIdentityError(t *testing.T, rec *httptest.ResponseRecorder, status int, want apigen.FieldError) {
	t.Helper()
	p := decodeProblem(t, rec)
	if rec.Code != status || p.Status != status || p.Code != want.Code || p.Title != want.Message ||
		p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{want}) {
		t.Fatalf("got %d %s, want %d and %v", rec.Code, rec.Body, status, want)
	}
}

func TestLEASE_026_IdentityFieldErrors(t *testing.T) {
	_, s := partyTestServer(t)
	mismatch := apigen.FieldError{Field: "identityType", Code: "leasing.party_identity_type_mismatch", Message: "證號類別與客戶類別不符"}
	required := apigen.FieldError{Field: "identityNumber", Code: "leasing.party_identity_required", Message: "請填寫證號"}
	for i, body := range []string{
		identityBody("company", "passport", "TEST1"), identityBody("company", "national_id", "A100001231"),
		identityBody("company", "resident_permit", "A800001235"), identityBody("person", "business_id", "00001274"),
	} {
		_, rec := s.send(createParty(asStaff, fmt.Sprint("mismatch-", i), body))
		wantIdentityError(t, rec, 422, mismatch)
	}
	_, rec := s.send(createParty(asStaff, "missing", identityBody("person", "passport")))
	wantIdentityError(t, rec, 422, required)
	item := identityResult(t, s, createParty(asStaff, "original", identityBody("person", "passport", "TEST1")), 201)
	_, rec = s.send(updateParty(asStaff, item.ID, identityBody("person", "national_id")))
	wantIdentityError(t, rec, 422, required)
	_, rec = s.send(updateParty(asStaff, item.ID, identityBody("company", "passport")))
	wantIdentityError(t, rec, 422, mismatch)
	// With a different stored type, a blank passport number is missing.
	other := identityResult(t, s, createParty(asStaff, "national", identityBody("person", "national_id", "A100001231")), 201)
	for i, tc := range []struct{ kind, number, field string }{
		{"unknown", "TEST1", "identityType"}, {"passport", "", "identityNumber"}, {"passport", "　 ", "identityNumber"},
	} {
		body := identityBody("person", tc.kind, tc.number)
		for _, r := range []contractRequest{createParty(asStaff, fmt.Sprint("invalid-", i), body), updateParty(asStaff, other.ID, body)} {
			_, rec := s.send(r)
			p := decodeProblem(t, rec)
			if rec.Code != 422 || p.Errors == nil || len(*p.Errors) != 1 || (*p.Errors)[0].Field != tc.field {
				t.Errorf("%s: want 422 on %s, got %d %s", r.method, tc.field, rec.Code, rec.Body)
			}
		}
	}
	for _, tc := range []struct{ category, kind, number, message string }{
		{"person", "national_id", "A100001232", "身分證字號不正確，請確認"},
		{"person", "resident_permit", "ID00001238", "居留證號不正確，請確認"},
		{"company", "business_id", "00001271", "統一編號不正確，請確認"},
		{"person", "passport", "TEST-42", "護照號碼須為 5 到 20 個英文字母或數字"},
	} {
		body := identityBody(tc.category, tc.kind, tc.number)
		for _, r := range []contractRequest{createParty(asStaff, tc.kind, body), updateParty(asStaff, item.ID, body)} {
			_, rec := s.send(r)
			wantIdentityError(t, rec, 422, apigen.FieldError{
				Field: "identityNumber", Code: "leasing.party_" + tc.kind + "_invalid", Message: tc.message,
			})
		}
	}
	// The contract accepts a whitespace name; the domain must return both errors.
	body := strings.Replace(identityBody("person", "passport", "BAD-1"), "測試", "　 ", 1)
	_, rec = s.send(createParty(asStaff, "multiple", body))
	p := decodeProblem(t, rec)
	if rec.Code != 422 || p.Errors == nil || len(*p.Errors) != 2 ||
		!slices.Contains(*p.Errors, apigen.FieldError{Field: "name", Code: "leasing.party_name_required", Message: "請輸入客戶名稱"}) ||
		!slices.Contains(*p.Errors, apigen.FieldError{Field: "identityNumber", Code: "leasing.party_passport_invalid", Message: "護照號碼須為 5 到 20 個英文字母或數字"}) {
		t.Errorf("want both domain errors, got %s", rec.Body)
	}
}

func TestLEASE_026_KeepReplaceClearIdentity(t *testing.T) {
	tx, s := partyTestServer(t)
	create := createParty(asStaff, "original", identityBody("person", "passport", "TEST1234"))
	item := identityResult(t, s, create, 201)
	put := func(body string) identityResponse {
		t.Helper()
		got := identityResult(t, s, updateParty(asStaff, item.ID, body), 200)
		if got.ID != item.ID || identityResult(t, s, viewParty(asStaff, item.ID), 200) != got {
			t.Fatal("update and stored identity differ")
		}
		return got
	}
	if put(identityBody("person", "passport")) != item {
		t.Fatal("omitting only the number should retain the identity")
	}
	storedIdentity(t, tx, item.ID, "passport", "TEST1234")
	for _, blank := range []string{"", " 　 "} {
		if put(identityBody("person", "passport", blank)) != item {
			t.Fatal("a blank number with the same type should retain the identity")
		}
		storedIdentity(t, tx, item.ID, "passport", "TEST1234")
	}
	for _, tc := range []struct{ kind, raw, normalized string }{
		{"passport", "　ｔｅｓｔ５６７８ ", "TEST5678"}, {"national_id", "A100001231", "A100001231"},
	} {
		got := put(identityBody("person", tc.kind, tc.raw))
		if got.Type != tc.kind || got.Display == "" || got.Display == item.Display {
			t.Errorf("replacement not reflected: %+v", got)
		}
		storedIdentity(t, tx, item.ID, tc.kind, tc.normalized)
	}
	if got := put(partyBody); got.Type != "" || got.Display != "" {
		t.Errorf("identity not cleared: %+v", got)
	}
	var cleared bool
	err := tx.QueryRow(t.Context(), `SELECT identity_type IS NULL AND identity_ciphertext IS NULL
		AND identity_lookup IS NULL FROM leasing_party WHERE id=$1`, item.ID).Scan(&cleared)
	if err != nil || !cleared {
		t.Errorf("identity columns not cleared: %v", err)
	}
}

func TestLEASE_026_IdentityUniqueness(t *testing.T) {
	tx, s := partyTestServer(t)
	const number = "A100001231"
	body := identityBody("person", "national_id", number)
	first := identityResult(t, s, createParty(asStaff, "first", identityBody("person", "national_id", "　ａ１００００１２３１ ")), 201)
	storedIdentity(t, tx, first.ID, "national_id", number)
	identityResult(t, s, updateParty(asStaff, first.ID, body), 200)
	_, rec := s.send(createParty(asAdmin, "duplicate", body))
	wantIdentityError(t, rec, 409, identityTaken)
	other := identityResult(t, s, createParty(asAdmin, "different", identityBody("person", "national_id", "I200001235")), 201)
	if other.ID == first.ID {
		t.Fatal("same name with different identities must create distinct parties")
	}
	_, rec = s.send(updateParty(asStaff, other.ID, body))
	wantIdentityError(t, rec, 409, identityTaken)
	storedIdentity(t, tx, other.ID, "national_id", "I200001235")
	identityResult(t, s, createParty(asStaff, "another-type", identityBody("person", "passport", number)), 201)
}

func TestLEASE_026_ConcurrentIdentityCreation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	key := fmt.Sprintf("race-%d", time.Now().UnixNano())
	body := strings.Replace(identityBody("person", "passport", "RACETEST42"), "測試", key, 1)
	defer func() {
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_party WHERE name=$1", key); err != nil {
			t.Error(err)
		}
	}()
	first := createParty(asStaff, key+"-1", body)
	second := createParty(asAdmin, key+"-2", body)
	rec := runBlockedPropertyRequest(t, ctx, pool, first, second, 201, "")
	wantIdentityError(t, rec, 409, identityTaken)
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM leasing_party WHERE name=$1", key).Scan(&count); err != nil || count != 1 {
		t.Errorf("created %d parties, %v, want one", count, err)
	}
}

func rejectIdentityLeaks(t *testing.T, output string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if strings.Contains(output, secret) || strings.Contains(output, hex.EncodeToString([]byte(secret))) ||
			strings.Contains(output, base64.StdEncoding.EncodeToString([]byte(secret))) {
			t.Error("identity material exposed")
		}
	}
}

func TestLEASE_027_IdentityIdempotency(t *testing.T) {
	tx, s := partyTestServer(t)
	const raw = "　ｔｅｓｔ１２３４ "
	r := createParty(asStaff, "identity-replay", identityBody("person", "passport", raw))
	_, first := s.send(r)
	var item identityResponse
	if first.Code != 201 || json.Unmarshal(first.Body.Bytes(), &item) != nil || item.ID == "" {
		t.Fatal("expected a new party")
	}
	ciphertext, lookup := storedIdentity(t, tx, item.ID, "passport", "TEST1234")
	var hash, result string
	err := tx.QueryRow(t.Context(), `SELECT request_hash, result::text FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2 AND action='leasing.party.create'`, activeID, r.idempotencyKey).Scan(&hash, &result)
	if err != nil {
		t.Fatal(err)
	}
	// Reconstruct the platform hash independently, substituting the verified
	// blind index (JSON byte slice) for the number in the application input.
	input := fmt.Sprintf(`{"Category":"person","Name":"測試","Phones":[],"IdentityType":"passport","IdentityNumber":%q}`, base64.StdEncoding.EncodeToString(lookup))
	want := sha256.Sum256([]byte("leasing.party.create\n" + input))
	if hash != hex.EncodeToString(want[:]) {
		t.Error("request hash does not match the blind-index input")
	}
	rejectIdentityLeaks(t, result, raw, "TEST1234", string(ciphertext), string(lookup))
	var saved struct{ ID, IdentityType, IdentityDisplay string }
	if err := json.Unmarshal([]byte(result), &saved); err != nil || saved.ID != item.ID || saved.IdentityType != "passport" ||
		saved.IdentityDisplay != item.Display || !regexp.MustCompile(`^TES[^A-Za-z0-9]+34$`).MatchString(saved.IdentityDisplay) {
		t.Error("stored result must contain the party ID, type and masked display")
	}
	_, replay := s.send(r)
	if replay.Code != 201 || replay.Body.String() != first.Body.String() {
		t.Error("replay returned a different party")
	}
	var audits int
	err = tx.QueryRow(t.Context(), `SELECT count(*) FROM platform_audit_log
		WHERE target_id=$1 AND action='leasing.party.create'`, item.ID).Scan(&audits)
	if err != nil || audits != 1 {
		t.Errorf("creation audits after replay = %d, %v", audits, err)
	}
	// The replacement has the same mask, but must not replay the first result.
	r.body = identityBody("person", "passport", "TEST9934")
	_, rec := s.send(r)
	if rec.Code != 422 || decodeProblem(t, rec).Code != "platform.idempotency_key_reused" {
		t.Errorf("changed identity: got %d %s", rec.Code, rec.Body)
	}
	rejectIdentityLeaks(t, rec.Body.String(), "TEST9934", "TEST1234")
}

func TestLEASE_027_RequestHashWithoutIdentity(t *testing.T) {
	tx, s := partyTestServer(t)
	r := createParty(asStaff, "without-identity", `{"category":"person","name":"測試","phones":[]}`)
	identityResult(t, s, r, 201)
	var hash string
	err := tx.QueryRow(t.Context(), `SELECT request_hash FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2 AND action='leasing.party.create'`, activeID, r.idempotencyKey).Scan(&hash)
	if err != nil {
		t.Fatal(err)
	}
	const input = `{"Category":"person","Name":"測試","Phones":[]}`
	want := sha256.Sum256([]byte("leasing.party.create\n" + input))
	if hash != hex.EncodeToString(want[:]) {
		t.Error("request hash changed for a party without identity")
	}
}

func TestLEASE_026_IdentityNumberWithoutType(t *testing.T) {
	tx, s := partyTestServer(t)
	const body = `{"category":"person","name":"測試","phones":[],"identityNumber":"TEST1"}`
	missing := apigen.FieldError{Field: "identityType", Code: "platform.invalid_request", Message: "請求內容格式不正確"}
	r := createParty(asStaff, "no-type", body)
	_, rec := s.send(r)
	wantIdentityError(t, rec, 422, missing)

	_, rec = s.send(createParty(asStaff, "no-type-or-name", strings.Replace(body, "測試", " ", 1)))
	p := decodeProblem(t, rec)
	if rec.Code != 422 || p.Errors == nil || len(*p.Errors) != 2 || !slices.Contains(*p.Errors, missing) ||
		!slices.Contains(*p.Errors, apigen.FieldError{Field: "name", Code: "leasing.party_name_required", Message: "請輸入客戶名稱"}) {
		t.Fatalf("want both name and identityType errors, got %s", rec.Body)
	}
	partyList(t, s, "", 0)

	// ADR 0037 voids the refused key. A correction uses a fresh key.
	r.body = identityBody("person", "passport", "TEST1")
	_, rec = s.send(r)
	if rec.Code != 409 || decodeProblem(t, rec).Code != "platform.idempotency_key_refused" {
		t.Fatalf("expected a refused key, got %d %s", rec.Code, rec.Body)
	}
	r.idempotencyKey = "corrected-type"
	item := identityResult(t, s, r, 201)
	storedIdentity(t, tx, item.ID, "passport", "TEST1")
}

func TestLEASE_027_ReplayWithUntypedIdentity(t *testing.T) {
	_, s := partyTestServer(t)
	r := createParty(asStaff, "add-number", `{"category":"person","name":"測試","phones":[]}`)
	identityResult(t, s, r, 201)
	r.body = `{"category":"person","name":"測試","phones":[],"identityNumber":"A100001231"}`
	_, rec := s.send(r)
	if rec.Code != 422 || decodeProblem(t, rec).Code != "platform.idempotency_key_reused" {
		t.Fatalf("adding a number without a type: got %d %s, want key reuse error", rec.Code, rec.Body)
	}
}

func TestLEASE_026_BlankIdentityWithoutType(t *testing.T) {
	tx, s := partyTestServer(t)
	const blank = " 　 "
	r := createParty(asStaff, "blank-number", `{"category":"person","name":"測試","phones":[],"identityNumber":"`+blank+`"}`)
	item := identityResult(t, s, r, 201)
	var absent bool
	err := tx.QueryRow(t.Context(), `SELECT identity_type IS NULL AND identity_ciphertext IS NULL
		AND identity_lookup IS NULL FROM leasing_party WHERE id=$1`, item.ID).Scan(&absent)
	if err != nil || !absent || item.Type != "" || item.Display != "" {
		t.Fatalf("expected a party without identity: %v", err)
	}
	r.body = `{"category":"person","name":"測試","phones":[]}`
	if identityResult(t, s, r, 201) != item {
		t.Error("omitting the blank number must replay the same party")
	}
	_, rec := s.send(createParty(asStaff, "typed-blank", identityBody("person", "passport", blank)))
	wantIdentityError(t, rec, 422, apigen.FieldError{
		Field: "identityNumber", Code: "leasing.party_identity_required", Message: "請填寫證號",
	})
}

func TestLEASE_026_UpdateIdentityNumberWithoutType(t *testing.T) {
	tx, s := partyTestServer(t)
	item := identityResult(t, s, createParty(asStaff, "original", identityBody("person", "passport", "TEST1")), 201)
	const body = `{"category":"person","name":"測試","phones":[],"identityNumber":"TEST2"}`
	_, rec := s.send(updateParty(asStaff, item.ID, body))
	wantIdentityError(t, rec, 422, apigen.FieldError{
		Field: "identityType", Code: "platform.invalid_request", Message: "請求內容格式不正確",
	})
	storedIdentity(t, tx, item.ID, "passport", "TEST1")

	got := identityResult(t, s, updateParty(asStaff, item.ID, strings.Replace(body, "TEST2", " 　 ", 1)), 200)
	if got.Type != "" || got.Display != "" || identityResult(t, s, viewParty(asStaff, item.ID), 200) != got {
		t.Error("a blank number without a type should clear the identity")
	}
}

func TestLEASE_026_ChangePartyCategoryWithIdentity(t *testing.T) {
	for _, tc := range []struct{ name, body, kind, display string }{
		{"clear", `{"category":"company","name":"測試","phones":[]}`, "", ""},
		{"replace", identityBody("company", "business_id", "00001274"), "business_id", "00001274"},
		{"mismatch", identityBody("company", "passport", "TEST1"), "passport", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := partyTestServer(t)
			item := identityResult(t, s, createParty(asStaff, "original", identityBody("person", "passport", "TEST1")), 201)
			r := updateParty(asStaff, item.ID, tc.body)
			if tc.name == "mismatch" {
				_, rec := s.send(r)
				wantIdentityError(t, rec, 422, apigen.FieldError{
					Field: "identityType", Code: "leasing.party_identity_type_mismatch", Message: "證號類別與客戶類別不符",
				})
				storedIdentity(t, tx, item.ID, "passport", "TEST1")
				return
			}
			got := identityResult(t, s, r, 200)
			if got.ID != item.ID || got.Type != tc.kind || got.Display != tc.display ||
				identityResult(t, s, viewParty(asStaff, item.ID), 200) != got {
				t.Errorf("unexpected identity after category change: %+v", got)
			}
			var category string
			if err := tx.QueryRow(t.Context(), "SELECT category FROM leasing_party WHERE id=$1", item.ID).Scan(&category); err != nil || category != "company" {
				t.Errorf("stored category = %q, %v, want company", category, err)
			}
			if tc.kind != "" {
				storedIdentity(t, tx, item.ID, tc.kind, tc.display)
			}
		})
	}
}
