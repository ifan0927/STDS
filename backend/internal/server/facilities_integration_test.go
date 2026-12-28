//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

func TestFacilityList(t *testing.T) {
	ctx := t.Context()
	pool := openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	handler, err := server.New(server.Config{
		Logger: slog.New(slog.DiscardHandler), Authenticate: authenticateFromHeader,
		Deps:  usecase.NewDeps(postgres.TxRunner{Pool: tx}, nopAudit{}, nil, time.Now),
		Users: newMemUsers(), Facilities: leasing.FacilityStore{Pool: pool},
		Parties:    leasing.PartyStore{Pool: pool},
		Properties: leasing.PropertyStore{Pool: pool},
		Rooms:      leasing.RoomStore{Pool: pool},
		Leases:     leasing.LeaseStore{Pool: pool},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := contractServer{handler: handler}
	check := func(query string, total int, names string) {
		t.Helper()
		_, rec := s.send(contractRequest{method: "GET", path: "/facilities" + query, actor: asStaff})
		var page apigen.FacilityList
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		if query == "" && (page.Page != 1 || page.PageSize != 20) {
			t.Errorf("unexpected page defaults: %s", rec.Body)
		}
		var got []string
		for i, item := range page.Items {
			wantFacilityActions(t, item)
			if query == "" && (item.Status != "active" || (item.Category == "room") != (len(got) < 7)) {
				t.Errorf("unexpected initial category or status: %+v", item)
			}
			if i > 0 && item.Name == page.Items[i-1].Name && item.Id.String() <= page.Items[i-1].Id.String() {
				t.Errorf("tied names out of ID order: %s", rec.Body)
			}
			got = append(got, item.Name)
		}
		if page.Items == nil || page.Total != total || strings.Join(got, " ") != names {
			t.Errorf("%s: got %s, want total %d and names %q", query, rec.Body, total, names)
		}
	}
	check("", 22, "冷氣 床組 書桌 椅子 矮櫃 衣櫥 電視 傢俱設備 其他 冷氣機 有線電視 洗衣機 消防設備 監視設備 網路設備 自來水 鋁門窗 鐵捲門 門禁設備 開飲機")
	check("?page=2", 22, "電力照明 電梯")
	check("?q=冷氣&category=public", 1, "冷氣機")
	check("?q=電&sort=name", 4, "有線電視 電力照明 電梯 電視")
	check("?q=電&sort=-name&pageSize=2", 4, "電視 電梯")
	check("?page=3&pageSize=2&q=電", 4, "")
	check("?status=inactive", 0, "")

	if _, err := tx.Exec(ctx, `INSERT INTO leasing_facility (id, category, name) VALUES
		($1, 'room', 'WiFi'), ($2, 'public', 'WiFi')`, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	check("?q=wifi&sort=name", 2, "WiFi WiFi")

	const insert = "INSERT INTO leasing_facility(category, name, status) VALUES ('public', '冷氣', 'inactive')"
	if _, err := tx.Exec(ctx, insert); err != nil {
		t.Fatal(err)
	}
	check("?status=inactive&category=public&q=冷", 1, "冷氣")
	check("?status=active&q=冷", 2, "冷氣 冷氣機")
	_, err = tx.Exec(ctx, insert)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Errorf("duplicate within a category: got %v, want unique violation", err)
	}
}

func TestLEASE_001_FacilityConstraints(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	const insert = "INSERT INTO leasing_facility(category, name) VALUES ('room', $1)"
	for _, name := range []string{"wifi", " A", "A ", "　A", "A　"} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, insert, "Wifi"); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, insert, name)
		_ = tx.Rollback(ctx)
		want := "23514"
		if name == "wifi" {
			want = "23505"
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != want {
			t.Errorf("insert %q: got %v, want SQLSTATE %s", name, err, want)
		}
	}
}

func facilityServer(t *testing.T, pool *pgxpool.Pool, db postgres.Beginner) contractServer {
	t.Helper()
	h, err := server.New(server.Config{
		Logger: slog.New(slog.DiscardHandler), Authenticate: authenticateFromHeader,
		IdentityNumbers: testIdentityProtector(t),

		Deps:  usecase.NewDeps(postgres.TxRunner{Pool: db}, postgres.AuditWriter{Pool: pool}, postgres.IdempotencyStore{}, time.Now),
		Users: newMemUsers(), Facilities: leasing.FacilityStore{Pool: pool},
		Parties:    leasing.PartyStore{Pool: pool},
		Properties: leasing.PropertyStore{Pool: pool},
		Rooms:      leasing.RoomStore{Pool: pool},
		Leases:     leasing.LeaseStore{Pool: pool},
	})
	if err != nil {
		t.Fatal(err)
	}
	return contractServer{handler: h}
}

func wantDuplicateFacility(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != 409 {
		t.Fatalf("duplicate = %d %s, want 409", rec.Code, rec.Body)
	}
	p := decodeProblem(t, rec)
	if p.Code != "leasing.facility_name_taken" || p.Errors == nil || !slices.ContainsFunc(*p.Errors, func(e apigen.FieldError) bool { return e.Field == "name" }) {
		t.Errorf("want name conflict, got %s", rec.Body)
	}
}

func TestLEASE_001_CreateFacility(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	s := facilityServer(t, pool, tx)
	r := createFacility(asStaff, "first", `{"category":"room","name":" 　Wifi　 "}`)
	_, rec := s.send(r)
	var item apigen.Facility
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Name != "Wifi" || item.Category != "room" || item.Status != "active" {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	wantFacilityActions(t, item)
	_, again := s.send(r)
	if again.Code != 201 || again.Body.String() != rec.Body.String() {
		t.Errorf("replay = %d %s, want 201 %s", again.Code, again.Body, rec.Body)
	}
	_, duplicate := s.send(createFacility(asStaff, "second", `{"category":"room","name":"　wifi "}`))
	wantDuplicateFacility(t, duplicate)
	var n int
	err = tx.QueryRow(ctx, `SELECT count(*) FROM leasing_facility f JOIN platform_audit_log a ON a.target_id = f.id::text
		WHERE f.id = $1 AND f.name = 'Wifi' AND f.category = 'room' AND a.actor_id = $2
		AND a.action = 'leasing.facility.create' AND a.target_type = 'facility'`, item.Id.String(), activeID).Scan(&n)
	if err != nil || n != 1 {
		t.Errorf("stored Wifi with matching audit: got %d, %v, want 1", n, err)
	}
	_, other := s.send(createFacility(asAdmin, "third", `{"category":"public","name":"Wifi"}`))
	if other.Code != 201 {
		t.Fatalf("same name in another list = %d %s", other.Code, other.Body)
	}
	_, list := s.send(contractRequest{method: "GET", path: "/facilities?q=wifi", actor: asStaff})
	var page apigen.FacilityList
	if list.Code != 200 || json.Unmarshal(list.Body.Bytes(), &page) != nil || len(page.Items) != 2 ||
		page.Items[0].Category != "room" || page.Items[1].Category != "public" || page.Items[0].Name != "Wifi" || page.Items[1].Name != "Wifi" {
		t.Errorf("want Wifi in both lists, got %d %s", list.Code, list.Body)
	}
}

func TestLEASE_001_ConcurrentCreate(t *testing.T) {
	pool := openDB(t)
	s := facilityServer(t, pool, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	name := time.Now().UTC().Format("150405.000000000")
	lock, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_facility WHERE category = 'room' AND name = $1", name); err != nil {
			t.Error(err)
		}
	}()
	var wg sync.WaitGroup
	defer wg.Wait()
	defer func() { _ = lock.Rollback(t.Context()) }()
	if _, err := lock.Exec(ctx, "LOCK TABLE leasing_facility IN SHARE MODE"); err != nil {
		t.Fatal(err)
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, key := range []string{"a", "b"} {
		wg.Go(func() {
			_, rec := s.send(createFacility(asStaff, key+name, `{"category":"room","name":"`+name+`"}`))
			results <- rec
		})
	}
	// Hold both INSERTs at the table lock, even if the handler checks for
	// duplicates before writing. Only release once both writers are waiting.
	for {
		var waiting int
		err := lock.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE relation = 'leasing_facility'::regclass
			AND mode = 'RowExclusiveLock' AND NOT granted AND pg_backend_pid() = ANY(pg_blocking_pids(pid))`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting == 2 {
			break
		}
		select {
		case rec := <-results:
			t.Fatalf("request ended before both inserts: %d %s", rec.Code, rec.Body)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	a, b := <-results, <-results
	if b.Code == 201 {
		a, b = b, a
	}
	if a.Code != 201 {
		t.Fatalf("want one creation, got %d %s and %d %s", a.Code, a.Body, b.Code, b.Body)
	}
	wantDuplicateFacility(t, b)
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM leasing_facility WHERE category = 'room' AND name = $1", name).Scan(&n); err != nil || n != 1 {
		t.Errorf("created rows = %d, %v, want 1", n, err)
	}
}
