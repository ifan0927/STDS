//go:build integration

package server_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

func TestLEASE_027_ViewIdentityLogs(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	// AccessLog uses the server logger; ProblemFrom uses the default logger.
	var access, problems bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&problems, nil)))
	defer slog.SetDefault(previous)
	h, err := server.New(server.Config{
		Logger: slog.New(slog.NewJSONHandler(&access, nil)), Authenticate: authenticateFromHeader,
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
	const number = "TESTLOGPASSPORT"
	body := identityBody("person", "passport", number)
	item := identityResult(t, s, createParty(asStaff, "view-logs", body), 201)
	ciphertext, lookup := storedIdentity(t, tx, item.ID, "passport", number)

	view := func(status int) {
		t.Helper()
		access.Reset()
		problems.Reset()
		_, rec := s.send(viewIdentity(asStaff, item.ID))
		rejectIdentityLeaks(t, access.String(), number, string(ciphertext), string(lookup))
		rejectIdentityLeaks(t, problems.String(), number, string(ciphertext), string(lookup))
		id := rec.Header().Get("X-Request-Id")
		if rec.Code != status || id == "" || !strings.Contains(access.String(), id) {
			t.Fatalf("view identity = %d, want %d and a matching access log", rec.Code, status)
		}
		if status == 500 && (!strings.Contains(problems.String(), id) || !strings.Contains(problems.String(), "db:23514")) {
			t.Fatal("missing audit constraint failure in the default logger")
		}
	}
	view(200)
	if _, err := tx.Exec(ctx, `ALTER TABLE platform_audit_log ADD CONSTRAINT reject_identity_view
		CHECK (action <> 'leasing.party.view_identity') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	view(500)
}
