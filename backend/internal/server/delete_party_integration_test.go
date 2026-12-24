//go:build integration

package server_test

import (
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func wantPartyNotFound(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != 404 || decodeProblem(t, rec).Code != "leasing.party_not_found" {
		t.Fatalf("DELETE = %d %s, want 404 leasing.party_not_found", rec.Code, rec.Body)
	}
}

func TestLEASE_007_DeletePartyAndPhones(t *testing.T) {
	ctx := t.Context()
	tx, s := partyTestServer(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party(id, category, name)
		VALUES ($1, 'company', '三和'), ($2, 'company', '三和')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party_phone(party_id, position, number)
		VALUES ($1, 1, '02-123#4'), ($1, 2, '9'), ($2, 1, '9')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
		t.Fatal(err)
	}
	r := deleteParty(asAdmin, activeID)
	_, rec := s.send(r)
	if rec.Code != 204 {
		t.Fatalf("DELETE = %d %s, want 204", rec.Code, rec.Body)
	}
	wantEmptyDelete(t, rec.Body.Bytes())
	var parties, phones int
	err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM leasing_party WHERE id = $1),
		(SELECT count(*) FROM leasing_party_phone WHERE party_id = $1)`, activeID).Scan(&parties, &phones)
	if err != nil || parties != 0 || phones != 0 {
		t.Errorf("remaining parties = %d, phones = %d, %v, want neither", parties, phones, err)
	}
	_, other := s.send(viewParty(asStaff, pendingID))
	checkParty(t, other, asStaff, pendingID, "company", "三和", "9")
	_, again := s.send(r)
	wantPartyNotFound(t, again)

	var total, matching int
	err = tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1
		AND action = 'leasing.party.delete' AND target_type = 'party' AND target_id = $2)
		FROM platform_audit_log WHERE id > $3`, adminID, activeID, before).Scan(&total, &matching)
	if err != nil || total != 1 || matching != 1 {
		t.Errorf("audits = %d, matching = %d, %v, want one deletion targeting only the party ID", total, matching, err)
	}
}

func TestLEASE_007_DeleteMissingParty(t *testing.T) {
	tx, s := partyTestServer(t)
	req, rec := s.send(deleteParty(asAdmin, unknownID))
	wantPartyNotFound(t, rec)
	loadContract(t).validate(t, req, rec)
	var n int
	if err := tx.QueryRow(t.Context(), "SELECT count(*) FROM platform_audit_log WHERE target_id = $1", unknownID).Scan(&n); err != nil || n != 0 {
		t.Errorf("missing party audits = %d, %v, want none", n, err)
	}
}

func TestLEASE_007_ConcurrentPartyDeletes(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	s := facilityServer(t, pool, pool)
	var id string
	if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_party WHERE id = $1", id); err != nil {
			t.Error(err)
		}
	}()

	lock, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	defer func() { _ = lock.Rollback(t.Context()) }()
	// Allow ordinary reads but hold both DELETEs (or SELECTs FOR UPDATE)
	// until PostgreSQL confirms that both requests are waiting.
	if _, err := lock.Exec(ctx, "LOCK TABLE leasing_party IN EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, actor := range []string{asAdmin, activeID + ":admin"} {
		wg.Go(func() {
			_, rec := s.send(deleteParty(actor, id))
			results <- rec
		})
	}
	for {
		var waiting int
		err := lock.QueryRow(ctx, `SELECT count(DISTINCT pid) FROM pg_locks
			WHERE relation = 'leasing_party'::regclass AND NOT granted
			AND pg_backend_pid() = ANY(pg_blocking_pids(pid))`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting == 2 {
			break
		}
		select {
		case rec := <-results:
			t.Fatalf("DELETE returned before both writers were waiting: %d %s", rec.Code, rec.Body)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	a, b := <-results, <-results
	if b.Code == 204 {
		a, b = b, a
	}
	if a.Code != 204 {
		t.Fatalf("want one successful DELETE, got %d %s and %d %s", a.Code, a.Body, b.Code, b.Body)
	}
	wantEmptyDelete(t, a.Body.Bytes())
	wantPartyNotFound(t, b)
	var parties, audits int
	err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM leasing_party WHERE id = $1),
		(SELECT count(*) FROM platform_audit_log WHERE target_id = $1::uuid::text AND action = 'leasing.party.delete')`, id).Scan(&parties, &audits)
	if err != nil || parties != 0 || audits != 1 {
		t.Errorf("parties = %d, audits = %d, %v, want 0 and 1", parties, audits, err)
	}
}
