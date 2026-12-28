//go:build integration

package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

func TestLEASE_027_IdentityPrivacy(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	previous := slog.Default()
	slog.SetDefault(logger)
	defer slog.SetDefault(previous)
	h, err := server.New(server.Config{
		Logger: logger, Authenticate: authenticateFromHeader,
		Deps:            usecase.NewDeps(postgres.TxRunner{Pool: tx}, postgres.AuditWriter{Pool: pool}, postgres.IdempotencyStore{}, time.Now),
		IdentityNumbers: testIdentityProtector(t),
		Users:           newMemUsers(), Facilities: sampleFacilities{}, Parties: leasing.PartyStore{Pool: pool},
		Properties: sampleProperties{}, Rooms: sampleRooms{},
		Leases: sampleLeases{},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := contractServer{handler: h}
	var secrets []string
	write := func(id, key, raw, normalized string, status int) string {
		t.Helper()
		body := identityBody("person", "passport", raw)
		r := createParty(asStaff, key, body)
		if id != "" {
			r = updateParty(asAdmin, id, body)
		}
		logs.Reset()
		req, rec := s.send(r)
		if rec.Code != status || logs.Len() == 0 {
			t.Fatalf("%s: status %d, want %d and a request log", r.method, rec.Code, status)
		}
		secrets = append(secrets, raw, normalized)
		if status < 400 {
			var item identityResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &item); err != nil || item.ID == "" {
				t.Fatal("missing party")
			}
			id = item.ID
			ciphertext, lookup := storedIdentity(t, tx, id, "passport", normalized)
			secrets = append(secrets, string(ciphertext), string(lookup))
		}
		var audits string
		var matches int
		action := "leasing.party.create"
		if r.method == "PUT" {
			action = "leasing.party.update"
		}
		err := tx.QueryRow(ctx, `SELECT json_agg(a)::text, count(*) FILTER (WHERE action=$1 AND target_id=$2)
			FROM platform_audit_log a`, action, id).Scan(&audits, &matches)
		if err != nil || (status < 400 && matches != 1) {
			t.Fatalf("missing audits: %v", err)
		}
		rejectIdentityLeaks(t, logs.String(), secrets...)
		rejectIdentityLeaks(t, audits, secrets...)
		rejectIdentityLeaks(t, req.URL.String()+rec.Header().Get("Location")+rec.Body.String(), secrets...)
		return id
	}
	id := write("", "create", "ｆａｋｅ１２３４", "FAKE1234", 201)
	write("", "duplicate", "FAKE1234", "FAKE1234", 409)
	write(id, "", "test5678", "TEST5678", 200)
	write("", "second", "TAKEN123", "TAKEN123", 201)
	write(id, "", "TAKEN123", "TAKEN123", 409)
	write("", "invalid", "FAKE-234", "FAKE-234", 422)
	write(id, "", "TEST-678", "TEST-678", 422)
	// Exercise the default logger used by the unexpected error path as well.
	if _, err := tx.Exec(ctx, `ALTER TABLE leasing_party ADD CONSTRAINT reject_identity_write CHECK (identity_type IS NULL) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	write("", "failed", "FAIL1234", "FAIL1234", 500)
	write(id, "", "FAIL5678", "FAIL5678", 500)
}
