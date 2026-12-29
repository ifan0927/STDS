//go:build integration

package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

func TestLEASE_026_FindPartyByIdentityReadOnly(t *testing.T) {
	tx, s := partyTestServer(t)
	c := loadContract(t)
	cases := []struct{ category, kind, number, raw, display string }{
		{"person", "national_id", "A100001231", "　ａ１００００１２３１ ", "A10*****31"},
		{"person", "resident_permit", "A800001235", " ａ８００００１２３５　", "A80*****35"},
		{"company", "business_id", "00001274", "　００００１２７４ ", "00001274"},
		{"person", "passport", "TEST42", " ｔｅｓｔ４２　", "****42"},
	}
	ids := make(map[string]string)
	for _, tc := range cases {
		body := fmt.Sprintf(`{"category":%q,"name":"測試","phones":["02-123"],"emergencyContact":"聯絡人","identityType":%q,"identityNumber":%q}`,
			tc.category, tc.kind, tc.number)
		ids[tc.kind] = identityResult(t, s, createParty(asStaff, tc.kind, body), 201).ID
	}

	snapshot := func() string {
		t.Helper()
		var state string
		err := tx.QueryRow(t.Context(), `SELECT json_build_array(
			(SELECT json_agg(p ORDER BY id) FROM leasing_party p),
			(SELECT json_agg(n ORDER BY party_id, position) FROM leasing_party_phone n),
			(SELECT count(*) FROM platform_audit_log),
			(SELECT count(*) FROM platform_idempotency_key))::text`).Scan(&state)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	before := snapshot()
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			for _, actor := range []string{asAdmin, asStaff} {
				id := ids[tc.kind]
				_, view := s.send(viewParty(actor, id))
				var want, got map[string]any
				if view.Code != 200 || json.Unmarshal(view.Body.Bytes(), &want) != nil || want["id"] != id {
					t.Fatal("cannot view the seeded party")
				}
				req, rec := s.send(findPartyByIdentity(actor, tc.category, tc.kind, tc.raw))
				c.validate(t, req, rec)
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil ||
					got["identityType"] != tc.kind || got["identityDisplay"] != tc.display || !reflect.DeepEqual(got, want) {
					t.Errorf("got %d, want the same party, display and actions as GET", rec.Code)
				}
				if snapshot() != before {
					t.Fatal("lookup changed party data, audit count or idempotency key count")
				}
			}
		})
	}

	// Both numbers are valid passports. Only the first exists, as a national ID.
	for _, number := range []string{"A100001231", "OTHER42"} {
		req, rec := s.send(findPartyByIdentity(asStaff, "person", "passport", number))
		c.validate(t, req, rec)
		if rec.Code != 404 || decodeProblem(t, rec).Code != "leasing.party_not_found" {
			t.Errorf("got %d, want 404 leasing.party_not_found", rec.Code)
		}
		if snapshot() != before {
			t.Fatal("unsuccessful lookup changed party data, audit count or idempotency key count")
		}
	}
}

func TestLEASE_026_FindPartyByIdentityErrors(t *testing.T) {
	_, s := partyTestServer(t)
	c := loadContract(t)
	for _, tc := range []struct{ category, kind, number, message string }{
		{"person", "national_id", "A100001232", "身分證字號不正確，請確認"},
		{"person", "resident_permit", "A800001236", "居留證號不正確，請確認"},
		{"company", "business_id", "00001271", "統一編號不正確，請確認"},
		{"person", "passport", "TEST-42", "護照號碼須為 5 到 20 個英文字母或數字"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			req, rec := s.send(findPartyByIdentity(asStaff, tc.category, tc.kind, tc.number))
			c.validate(t, req, rec)
			wantIdentityError(t, rec, 422, apigen.FieldError{
				Field: "identityNumber", Code: "leasing.party_" + tc.kind + "_invalid", Message: tc.message,
			})
		})
	}
	for _, tc := range []struct{ category, number, field, code, message string }{
		{"person", "　 ", "identityNumber", "leasing.party_identity_required", "請填寫證號"},
		{"company", "TEST42", "identityType", "leasing.party_identity_type_mismatch", "證號類別與客戶類別不符"},
	} {
		req, rec := s.send(findPartyByIdentity(asStaff, tc.category, "passport", tc.number))
		c.validate(t, req, rec)
		wantIdentityError(t, rec, 422, apigen.FieldError{Field: tc.field, Code: tc.code, Message: tc.message})
	}
}

func TestLEASE_027_FindPartyByIdentityPrivacy(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var access, problems bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&problems, nil)))
	defer slog.SetDefault(previous)
	h, err := server.New(server.Config{
		Logger: slog.New(slog.NewJSONHandler(&access, nil)), Authenticate: authenticateFromHeader,
		Deps:            usecase.NewDeps(postgres.TxRunner{Pool: tx}, postgres.AuditWriter{Pool: pool}, postgres.IdempotencyStore{}, time.Now),
		IdentityNumbers: testIdentityProtector(t),
		Users:           newMemUsers(), Facilities: sampleFacilities{}, Parties: leasing.PartyStore{Pool: pool},
		Properties: sampleProperties{}, Rooms: sampleRooms{}, Leases: sampleLeases{},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := contractServer{handler: h}
	c := loadContract(t)
	const number = "TESTLOG1234"
	item := identityResult(t, s, createParty(asStaff, "privacy", identityBody("person", "passport", number)), 201)
	ciphertext, lookup := storedIdentity(t, tx, item.ID, "passport", number)

	check := func(raw, normalized string, status int, code string) {
		t.Helper()
		access.Reset()
		problems.Reset()
		req, rec := s.send(findPartyByIdentity(asStaff, "person", "passport", raw))
		secrets := []string{raw, normalized, number, string(ciphertext), string(lookup)}
		rejectIdentityLeaks(t, access.String(), secrets...)
		rejectIdentityLeaks(t, problems.String(), secrets...)
		rejectIdentityLeaks(t, req.URL.String()+fmt.Sprint(rec.Header())+rec.Body.String(), secrets...)
		id := rec.Header().Get("X-Request-Id")
		if rec.Code != status || id == "" || !strings.Contains(access.String(), id) {
			t.Fatalf("got %d, want %d and a matching access log", rec.Code, status)
		}
		if status == 500 && !strings.Contains(problems.String(), id) {
			t.Error("missing server error in the default logger")
		}
		if status >= 400 && decodeProblem(t, rec).Code != code {
			t.Errorf("expected problem code %s", code)
		}
		c.validate(t, req, rec)
	}
	check("ｔｅｓｔｌｏｇ１２３４", number, 200, "")
	check("testlog9934", "TESTLOG9934", 404, "leasing.party_not_found")
	check("testlog-1234", "TESTLOG-1234", 422, "leasing.party_passport_invalid")

	// Keep the matching lookup value but force decryption to fail.
	if _, err := tx.Exec(ctx, "UPDATE leasing_party SET identity_ciphertext = $1 WHERE id = $2", []byte("invalid"), item.ID); err != nil {
		t.Fatal(err)
	}
	check("testlog1234", number, 500, "platform.internal")
}
