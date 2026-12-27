//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"stds/backend/internal/apigen"
)

func TestNewPropertyIsManagedWithLandlordAndReplay(t *testing.T) {
	ctx := t.Context()
	tx, s := propertyTestServer(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party_phone(party_id, position, number)
		VALUES ($1, 2, '02-123#4'), ($1, 1, '9'), ($1, 3, '9'), ($2, 1, '8')`, adminID, inactiveID); err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
		t.Fatal(err)
	}
	name := "River" + strings.Repeat("樓", 45)
	address := strings.Repeat("址", 100)
	r := createProperty(asStaff, "new-property", " 　"+name+"　 ", " 　"+address+"　 ", adminID)
	req, rec := s.send(r)
	var item struct {
		ID, Name, DisplayName, Address, Status string
		AllowedActions                         []string
		Landlord                               struct {
			ID, Name, Category string
			Phones             []string
		}
	}
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &item) != nil {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	propertyDetails{}.checkResponse(t, rec)
	if item.ID == "" || item.Name != name || item.DisplayName != name || item.Address != address ||
		item.Status != "managed" || item.AllowedActions == nil || !slices.Equal(item.AllowedActions, []string{"leasing.property.update", "leasing.property.end", "leasing.room.create"}) {
		t.Errorf("unexpected new property: %s", rec.Body)
	}
	if item.Landlord.ID != adminID || item.Landlord.Name != "三和置業" || item.Landlord.Category != "company" ||
		!slices.Equal(item.Landlord.Phones, []string{"9", "02-123#4", "9"}) {
		t.Errorf("unexpected landlord: %s", rec.Body)
	}
	_, again := s.send(r)
	if again.Code != 201 || again.Body.String() != rec.Body.String() {
		t.Errorf("replay = %d %s, want 201 %s", again.Code, again.Body, rec.Body)
	}
	stored := propertyList(t, s, "", 1, name).Items[0]
	if stored.Id.String() != item.ID || stored.Address != address || stored.Status != "managed" || stored.LandlordId.String() != adminID {
		t.Errorf("stored property differs from creation: %+v", stored)
	}
	var total, matching int
	err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1
		AND action = 'leasing.property.create' AND target_type = 'property' AND target_id = $2)
		FROM platform_audit_log WHERE id > $3`, activeID, item.ID, before).Scan(&total, &matching)
	if err != nil || total != 1 || matching != 1 {
		t.Errorf("audits = %d, matching = %d, %v, want one audit targeting only the property ID", total, matching, err)
	}
}

func wantPropertyError(t *testing.T, rec *httptest.ResponseRecorder, status int, want apigen.FieldError) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("got %d %s, want %d", rec.Code, rec.Body, status)
	}
	p := decodeProblem(t, rec)
	if p.Code != want.Code || p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{want}) {
		t.Errorf("got %s, want %v", rec.Body, want)
	}
}

func TestCreatePropertyUnknownLandlord(t *testing.T) {
	_, s := propertyTestServer(t)
	req, rec := s.send(createProperty(asAdmin, "unknown", "河岸", "一號", unknownID))
	wantPropertyError(t, rec, 422, apigen.FieldError{
		Field: "landlordId", Code: "leasing.property_party_unknown", Message: "找不到這位客戶，請重新選擇",
	})
	loadContract(t).validate(t, req, rec)
}

func wantPropertyNameTaken(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	wantPropertyError(t, rec, 409, apigen.FieldError{
		Field: "name", Code: "leasing.property_name_taken", Message: "已有其他物業使用這個名稱或簡稱",
	})
}

func TestLEASE_008_PropertyNameUniqueness(t *testing.T) {
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID, inactiveID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(name, address, landlord_id, status)
		VALUES ('River', '一號', $1, 'managed'), ('Park', '二號', $1, 'ended')`, adminID); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"rIVER", " 　River　 ", "Park"} {
		t.Run(name, func(t *testing.T) {
			_, rec := s.send(createProperty(asAdmin, "duplicate"+strconv.Itoa(i), name, "三號", inactiveID))
			wantPropertyNameTaken(t, rec)
		})
	}
	_, rec := s.send(createProperty(asAdmin, "full-width", "Ｒｉｖｅｒ", "三號", inactiveID))
	if rec.Code != 201 {
		t.Fatalf("full-width name = %d %s", rec.Code, rec.Body)
	}
}

func TestLEASE_008_ConcurrentPropertyCreation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	s := facilityServer(t, pool, pool)
	var landlords []string
	defer func() {
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_property WHERE landlord_id = ANY($1::uuid[])", landlords); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_party WHERE id = ANY($1::uuid[])", landlords); err != nil {
			t.Error(err)
		}
	}()
	// Separate landlords keep a lock on the party from serializing the two inserts.
	for range 2 {
		var id string
		if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id").Scan(&id); err != nil {
			t.Fatal(err)
		}
		landlords = append(landlords, id)
		addPropertyPhone(t, pool, id)
	}
	lock, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	defer func() { _ = lock.Rollback(t.Context()) }()
	if _, err := lock.Exec(ctx, "LOCK TABLE leasing_property IN SHARE MODE"); err != nil {
		t.Fatal(err)
	}
	name := "河岸" + landlords[0]
	results := make(chan *httptest.ResponseRecorder, 2)
	for i, actor := range []string{asStaff, asAdmin} {
		wg.Go(func() {
			_, rec := s.send(createProperty(actor, landlords[i], name, "一號", landlords[i]))
			results <- rec
		})
	}
	// Wait until both requests are blocked by our table lock, either directly
	// or because one is waiting for the other before it reaches INSERT.
	for {
		var waiting int
		err := lock.QueryRow(ctx, `WITH RECURSIVE blocked(pid) AS (
			SELECT pg_backend_pid()
			UNION
			SELECT l.pid FROM pg_locks l
			JOIN blocked b ON b.pid = ANY(pg_blocking_pids(l.pid))
			WHERE NOT l.granted
		)
		SELECT count(*) FROM blocked WHERE pid <> pg_backend_pid()`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting == 2 {
			break
		}
		select {
		case rec := <-results:
			t.Fatalf("request ended before both requests were blocked: %d %s", rec.Code, rec.Body)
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
	wantPropertyNameTaken(t, b)
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM leasing_property WHERE name = $1", name).Scan(&count); err != nil || count != 1 {
		t.Errorf("created rows = %d, %v, want 1", count, err)
	}
}
