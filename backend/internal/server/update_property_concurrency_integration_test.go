//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

// The winning row alone cannot distinguish a fresh read from a stale one.
type propertyUpdateTrace struct{ statements []string }

func (p *propertyUpdateTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	sql := strings.ToLower(data.SQL)
	if strings.Contains(sql, "leasing_property") || strings.Contains(sql, "leasing_party") || strings.Contains(sql, "pg_advisory_xact_lock") {
		p.statements = append(p.statements, strings.Join(strings.Fields(sql), " "))
	}
	return ctx
}

func (*propertyUpdateTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (p *propertyUpdateTrace) check(t *testing.T) {
	t.Helper()
	q := p.statements
	lock := regexp.MustCompile(`\bselect (?:\w+\.)?id from leasing_property\b.* for update\b`)
	if len(q) < 2 || !lock.MatchString(q[0]) || !strings.Contains(q[1], "from leasing_property") || !strings.Contains(q[1], "status") {
		t.Fatalf("want ID-only property lock then separate read, got %q", q)
	}
	// Follow the first occurrence of each operation, including the check
	// itself so that checking names before taking the lock cannot pass.
	index := func(pattern string) int {
		re := regexp.MustCompile(pattern)
		for i, sql := range q {
			if re.MatchString(sql) {
				return i
			}
		}
		t.Fatalf("missing %s in %q", pattern, q)
		return -1
	}
	party := index(`\bselect (?:\w+\.)?id from leasing_party\b.* for update\b`)
	names := index(`pg_advisory_xact_lock\(2, ?1\)`)
	conflicts := index(`from leasing_property\b.*lower\(`)
	write := index(`\bupdate leasing_property\b`)
	if party <= 1 || names <= party || conflicts <= names || write <= conflicts {
		t.Errorf("want property, parties, name lock, conflict check, write in order, got %q", q)
	}
}

func TestLEASE_008_ConcurrentPropertyUpdatesLockThenRead(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	var id string
	var parties []string
	defer func() {
		if id != "" {
			if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_property WHERE id = $1", id); err != nil {
				t.Error(err)
			}
		}
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_party WHERE id = ANY($1::uuid[])", parties); err != nil {
			t.Error(err)
		}
	}()
	for range 2 {
		var party string
		if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id").Scan(&party); err != nil {
			t.Fatal(err)
		}
		parties = append(parties, party)
	}
	a, b := parties[0], parties[1]
	addPropertyPhone(t, pool, a, b)
	if err := pool.QueryRow(ctx, `INSERT INTO leasing_property(name, address, landlord_id)
		VALUES ('原址', '一號', $1) RETURNING id`, a).Scan(&id); err != nil {
		t.Fatal(err)
	}

	trace := &propertyUpdateTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	second := facilityServer(t, pool, conn)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var requests sync.WaitGroup
	defer requests.Wait()
	defer func() { _ = tx.Rollback(t.Context()) }()
	first := facilityServer(t, pool, tx)
	d := propertyDetails{"甲", "甲設施", "甲備註"}
	r := d.withRequest(t, updateProperty(asStaff, id, "甲樓", "二號", a))
	got := savedProperty(t, first, withPropertyContact(t, r, b))
	if got.Name != "甲樓" || got.Address != "二號" || got.ShortName != "甲" || got.FacilityNote != d.facilityNote ||
		got.Note != d.note || got.Landlord.Id.String() != a || got.Contact == nil || got.Contact.Id.String() != b {
		t.Fatalf("wrong first update: %+v", got)
	}

	d = propertyDetails{"乙", "乙設施", "乙備註"}
	r = withPropertyContact(t, d.withRequest(t, updateProperty(asAdmin, id, "乙樓", "三號", b)), a)
	result := make(chan *httptest.ResponseRecorder, 1)
	pid := conn.PgConn().PID()
	requests.Go(func() {
		_, rec := second.send(r)
		result <- rec
	})
	// Release the first transaction only once the second writer is waiting.
	for {
		var blocked bool
		if err := tx.QueryRow(ctx, "SELECT pg_backend_pid() = ANY(pg_blocking_pids($1))", pid).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case early := <-result:
			t.Fatalf("second PUT returned before commit: %d %s", early.Code, early.Body)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	rec := <-result
	var last apigen.Property
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &last) != nil || last.Id.String() != id ||
		last.Name != "乙樓" || last.DisplayName != "乙" || last.Address != "三號" || last.ShortName != "乙" ||
		last.FacilityNote != d.facilityNote || last.Note != d.note || last.Landlord.Id.String() != b ||
		last.Contact == nil || last.Contact.Id.String() != a {
		t.Fatalf("wrong second update: %d %s", rec.Code, rec.Body)
	}
	s := facilityServer(t, pool, pool)
	_, rec = s.send(viewProperty(asStaff, id))
	var stored apigen.Property
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &stored) != nil || !reflect.DeepEqual(propertyWithDelete(stored), last) {
		t.Errorf("stored = %d %s, want entire second update %+v", rec.Code, rec.Body, last)
	}
	trace.check(t)
}
