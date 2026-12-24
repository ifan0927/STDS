//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

func checkParty(t *testing.T, rec *httptest.ResponseRecorder, actor, id, category, name string, phones ...string) {
	t.Helper()
	var item apigen.Party
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Id.String() != id ||
		string(item.Category) != category || item.Name != name || item.Phones == nil || !slices.Equal(item.Phones, phones) {
		t.Fatalf("got %d %s, want %s %s %q with phones %q", rec.Code, rec.Body, id, category, name, phones)
	}
	wantPartyActions(actor)(t, rec.Body.Bytes())
}

func TestLEASE_005_ViewPartyPhoneOrder(t *testing.T) {
	ctx := t.Context()
	tx, s := partyTestServer(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party(id, category, name) VALUES
		($1, 'person', '王明'), ($2, 'company', '三和')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party_phone(party_id, position, number) VALUES
		($1, 3, '9'), ($1, 1, '9'), ($2, 1, '5'), ($1, 5, '3'), ($1, 4, '0'), ($1, 2, '02-123#4')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	_, rec := s.send(viewParty(asStaff, activeID))
	checkParty(t, rec, asStaff, activeID, "person", "王明", "9", "02-123#4", "9", "0", "3")
	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM platform_audit_log WHERE action = 'leasing.party.view'").Scan(&n); err != nil || n != 0 {
		t.Errorf("view audits = %d, %v, want none", n, err)
	}
}

func TestLEASE_004_ReplacePartyAndChangeCategory(t *testing.T) {
	ctx := t.Context()
	tx, s := partyTestServer(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party(id, category, name) VALUES
		($1, 'person', '王明'), ($2, 'company', '三和')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party_phone(party_id, position, number) VALUES
		($1, 1, '9'), ($1, 2, '7'), ($1, 3, '8'), ($2, 1, '5')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	body := `{"category":"company","name":" 　三和　 ","phones":[" 　02-123#4 ","02-123#4"]}`
	_, rec := s.send(updateParty(asStaff, activeID, body))
	checkParty(t, rec, asStaff, activeID, "company", "三和", "02-123#4", "02-123#4")
	_, rec = s.send(viewParty(asAdmin, activeID))
	checkParty(t, rec, asAdmin, activeID, "company", "三和", "02-123#4", "02-123#4")
	_, rec = s.send(updateParty(asAdmin, activeID, partyBody))
	checkParty(t, rec, asAdmin, activeID, "person", "王明")
	_, rec = s.send(viewParty(asStaff, activeID))
	checkParty(t, rec, asStaff, activeID, "person", "王明")
	_, rec = s.send(viewParty(asAdmin, pendingID))
	checkParty(t, rec, asAdmin, pendingID, "company", "三和", "5")

	var actors []string
	err := tx.QueryRow(ctx, `SELECT array_agg(actor_id ORDER BY actor_id) FROM platform_audit_log
		WHERE action = 'leasing.party.update' AND target_type = 'party' AND target_id = $1`, activeID).Scan(&actors)
	if err != nil || !slices.Equal(actors, []string{adminID, activeID}) {
		t.Errorf("update actors = %v, %v, want one audit per writer", actors, err)
	}
}

func TestLEASE_004_PartyNotFound(t *testing.T) {
	tx, s := partyTestServer(t)
	for _, r := range []contractRequest{viewParty(asStaff, unknownID), updateParty(asAdmin, unknownID, partyBody)} {
		t.Run(r.method, func(t *testing.T) {
			_, rec := s.send(r)
			if rec.Code != 404 || decodeProblem(t, rec).Code != "leasing.party_not_found" {
				t.Errorf("got %d %s, want 404 leasing.party_not_found", rec.Code, rec.Body)
			}
		})
	}
	var n int
	if err := tx.QueryRow(t.Context(), "SELECT count(*) FROM platform_audit_log WHERE target_id = $1", unknownID).Scan(&n); err != nil || n != 0 {
		t.Errorf("audits for missing party = %d, %v, want none", n, err)
	}
}

// Trace only the second writer. A correct final value alone cannot show
// whether the writer read a stale snapshot before obtaining the row lock.
type partyTrace struct {
	statements []string
}

func (p *partyTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	sql := strings.ToLower(data.SQL)
	if strings.Contains(sql, "leasing_party") {
		p.statements = append(p.statements, sql)
	}
	return ctx
}

func (*partyTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestLEASE_005_ConcurrentPartyUpdatesLockThenRead(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_party WHERE id = $1", id); err != nil {
			t.Error(err)
		}
	}()

	trace := &partyTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	second := facilityServer(t, pool, conn)

	// Keep the first PUT's savepoint changes uncommitted until the other
	// request is waiting on this transaction.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var requests sync.WaitGroup
	defer requests.Wait()
	defer func() { _ = tx.Rollback(t.Context()) }()
	first := facilityServer(t, pool, tx)
	name, number := strings.Repeat("名", 50), strings.Repeat("1", 20)
	body := `{"category":"company","name":" 　` + name + `　 ","phones":["　` + number + ` ","2","3","4","5"]}`
	_, rec := first.send(updateParty(asStaff, id, body))
	checkParty(t, rec, asStaff, id, "company", name, number, "2", "3", "4", "5")
	_, rec = first.send(viewParty(asStaff, id))
	checkParty(t, rec, asStaff, id, "company", name, number, "2", "3", "4", "5")

	req := updateParty(asAdmin, id, `{"category":"person","name":"李華","phones":["9","8","9"]}`)
	result := make(chan *httptest.ResponseRecorder, 1)
	pid := conn.PgConn().PID()
	requests.Go(func() {
		_, response := second.send(req)
		result <- response
	})
	for {
		var blocked bool
		err := pool.QueryRow(ctx, "SELECT $1::int = ANY(pg_blocking_pids($2))", tx.Conn().PgConn().PID(), pid).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case early := <-result:
			t.Fatalf("second PUT returned before lock release: %d %s", early.Code, early.Body)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	checkParty(t, <-result, asAdmin, id, "person", "李華", "9", "8", "9")
	lock := regexp.MustCompile(`(?s)\bselect\s+(?:\w+\.)?id\s+from\s+leasing_party\b.*\bfor\s+update\b`)
	read := regexp.MustCompile(`(?s)\bselect\b.*\bfrom\s+leasing_party\b`)
	if q := trace.statements; len(q) < 2 || !lock.MatchString(q[0]) || !read.MatchString(q[1]) ||
		!strings.Contains(q[1], "category") || !strings.Contains(q[1], "name") {
		t.Errorf("want ID-only lock then separate party read before writing, got %q", q)
	}
	s := facilityServer(t, pool, pool)
	_, rec = s.send(viewParty(asStaff, id))
	checkParty(t, rec, asStaff, id, "person", "李華", "9", "8", "9")
}
