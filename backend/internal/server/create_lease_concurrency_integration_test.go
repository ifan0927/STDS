//go:build integration

package server_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type leaseTrace struct{ statements []string }

func (tr *leaseTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	tr.statements = append(tr.statements, strings.Join(strings.Fields(strings.ToLower(q.SQL)), " "))
	return ctx
}

func (*leaseTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (tr *leaseTrace) check(t *testing.T, created bool) {
	t.Helper()
	first := func(parts ...string) int {
		for i, sql := range tr.statements {
			match := true
			for _, part := range parts {
				match = match && strings.Contains(sql, part)
			}
			if match {
				return i
			}
		}
		return -1
	}
	room := first("from leasing_room ", "for update")
	tenant := first("from leasing_party ", "for update")
	overlap := first("from leasing_lease", "start_date", "end_date")
	insert := first("insert into leasing_lease")
	if room < 0 || tenant <= room || overlap <= room || created != (insert >= 0) || created && insert <= max(tenant, overlap) {
		t.Errorf("want room lock before tenant lock and separate overlap check, insert only on success: %q", tr.statements)
	}
}

func TestLEASE_031_ConcurrentLeaseCreation(t *testing.T) {
	pool := openDB(t)
	property := managedRoomProperty(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var room string
	if err := pool.QueryRow(ctx, "INSERT INTO leasing_room(property_id, number, type) VALUES ($1, '101', 'suite') RETURNING id", property).Scan(&room); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months) VALUES ($1, 'monthly', 6500, 2)", room); err != nil {
		t.Fatal(err)
	}

	var tenants []string
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, `DELETE FROM leasing_charge WHERE lease_id IN
			(SELECT id FROM leasing_lease WHERE room_id = $1)`, room); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, "DELETE FROM leasing_lease WHERE room_id = $1", room); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, "DELETE FROM leasing_party WHERE id = ANY($1::uuid[])", tenants); err != nil {
			t.Error(err)
		}
	})
	for _, name := range []string{"王明", "林青"} {
		var id string
		if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', $1) RETURNING id", name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tenants = append(tenants, id)
		setTenantDetails(t, pool, id)
	}

	// Hold the room until both independent requests are inside PostgreSQL.
	gate, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var requests sync.WaitGroup
	defer requests.Wait()
	defer func() { _ = gate.Rollback(t.Context()) }()
	if _, err := gate.Exec(ctx, "SELECT id FROM leasing_room WHERE id = $1 FOR UPDATE", room); err != nil {
		t.Fatal(err)
	}
	a, b := monthlyLease(room), monthlyLease(room)
	a.TenantID, b.TenantID = tenants[0], tenants[1]
	b.StartDate = "2026-02-01"
	var traces [2]leaseTrace
	var results [2]*httptest.ResponseRecorder
	var pids []int32
	for i, r := range []contractRequest{a.request(asStaff, "first-"+room), b.request(asAdmin, "second-"+room)} {
		cfg := pool.Config().ConnConfig
		cfg.Tracer = &traces[i]
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close(context.Background()) })
		pids = append(pids, int32(conn.PgConn().PID()))
		s := facilityServer(t, pool, conn)
		requests.Go(func() { _, results[i] = s.send(r) })
	}
	for {
		var waiting int
		if err := gate.QueryRow(ctx, `SELECT count(*) FROM unnest($1::int[]) pid
			WHERE cardinality(pg_blocking_pids(pid)) > 0`, pids).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	requests.Wait()
	successes := 0
	for i, rec := range results {
		traces[i].check(t, rec.Code == 201)
		if rec.Code == 201 {
			successes++
		} else {
			wantRoomError(t, rec, 409, overlapError)
		}
	}
	var stored int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM leasing_lease WHERE room_id = $1", room).Scan(&stored); err != nil || successes != 1 || stored != 1 {
		t.Errorf("successes = %d, stored = %d, %v, want one of each", successes, stored, err)
	}
}
