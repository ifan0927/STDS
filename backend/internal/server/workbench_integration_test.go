//go:build integration

package server_test

import (
	"encoding/json"
	"log/slog"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

func workbenchServer(t *testing.T) (pgx.Tx, contractServer) {
	t.Helper()
	// January 1 in Taipei, still December 31 in UTC.
	now := func() time.Time { return time.Date(2026, 12, 31, 16, 1, 0, 0, time.UTC) }
	return workbenchServerAt(t, now)
}

func workbenchServerAt(t *testing.T, now func() time.Time) (pgx.Tx, contractServer) {
	t.Helper()
	tx, _ := roomTestServer(t)
	h, err := server.New(server.Config{
		Logger: slog.New(slog.DiscardHandler), Authenticate: authenticateFromHeader,
		IdentityNumbers: testIdentityProtector(t),
		Deps:            usecase.NewDeps(postgres.TxRunner{Pool: tx}, postgres.AuditWriter{}, postgres.IdempotencyStore{}, now),
		Users:           newMemUsers(), Facilities: sampleFacilities{}, Parties: sampleParties{},
		Properties: sampleProperties{}, Rooms: sampleRooms{}, Leases: leasing.LeaseStore{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tx, contractServer{handler: h}
}

func addWorkbenchLease(t *testing.T, tx pgx.Tx, room string, start, end int) string {
	t.Helper()
	var id string
	err := tx.QueryRow(t.Context(), `INSERT INTO leasing_lease
 (room_id,tenant_id,start_date,end_date,cycle,monthly_rent,billing_half_months)
 VALUES ($1,$2,date '2027-01-01' + $3::int,date '2027-01-01' + $4::int,'monthly',6000,2)
 RETURNING id`, room, inactiveID, start, end).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func workbench(t *testing.T, s contractServer, actor, query string, total int, numbers ...string) apigen.WorkbenchList {
	t.Helper()
	req, rec := s.send(contractRequest{method: "GET", path: "/workbench-rows" + query, actor: actor})
	loadContract(t).validate(t, req, rec)
	var page apigen.WorkbenchList
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || page.Items == nil {
		t.Fatalf("%s: got %d %s, want a workbench page", query, rec.Code, rec.Body)
	}
	var got []string
	for _, row := range page.Items {
		got = append(got, row.Room.Number)
		if row.AllowedActions == nil || len(row.AllowedActions) != 0 {
			t.Errorf("%s: expected empty actions, got %+v", query, row)
		}
	}
	if page.Total != total || !slices.Equal(got, numbers) {
		t.Fatalf("%s: got %v of %d, want %v of %d", query, got, page.Total, numbers, total)
	}
	return page
}

func TestLEASE_037_WorkbenchEarliestLease(t *testing.T) {
	tx, s := workbenchServer(t)
	room := addRoom(t, tx, pendingID, "101")
	addWorkbenchLease(t, tx, room, 1, 90)
	id := addWorkbenchLease(t, tx, room, -31, -1)
	addRoom(t, tx, pendingID, "102")
	page := workbench(t, s, asAdmin, "", 2, "101", "102")
	if page.Page != 1 || page.PageSize != 20 {
		t.Errorf("default page = %d, size = %d", page.Page, page.PageSize)
	}
	r := page.Items[0].Room
	if r.Id.String() != room || r.PropertyId.String() != pendingID || r.PropertyDisplayName != "大明" || r.Status != "rentable" {
		t.Errorf("unexpected room: %+v", r)
	}
	l := page.Items[0].Lease
	if l == nil || l.Id.String() != id || l.TenantName != "王明" || l.StartDate.String() != "2026-12-01" ||
		l.EndDate.String() != "2026-12-31" || l.Status != "expired" || l.DaysToEnd != -1 || !l.HasNext {
		t.Errorf("expected expired lease %s with successor, got %+v", id, l)
	}
	if page.Items[1].Lease != nil {
		t.Errorf("unexpected lease: %+v", page.Items[1].Lease)
	}
	workbench(t, s, asStaff, "?view=expiring", 1, "101")
	workbench(t, s, asStaff, "?view=all&pageSize=1&page=2", 2, "102")
	last := workbench(t, s, asStaff, "?pageSize=1&page=3", 2)
	if last.Page != 3 || last.PageSize != 1 {
		t.Errorf("empty page = %d, size = %d", last.Page, last.PageSize)
	}
	var audits int
	if err := tx.QueryRow(t.Context(), "SELECT count(*) FROM platform_audit_log WHERE action='leasing.workbench.list'").Scan(&audits); err != nil || audits != 0 {
		t.Errorf("audits = %d, %v", audits, err)
	}
}

func TestLEASE_038_WorkbenchExpiring(t *testing.T) {
	tx, s := workbenchServer(t)
	for _, tc := range []struct {
		number string
		end    int
	}{
		{"A10", 60}, {"A2", 60}, {"B", 61}, {"C", 0}, {"D", -90}, {"E", -91}, {"F", -120}, {"G", -1},
	} {
		addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, tc.number), -180, tc.end)
	}
	addWorkbenchLease(t, tx, addRoom(t, tx, activeID, "H"), 1, 30)
	addWorkbenchLease(t, tx, addRoom(t, tx, activeID, "A1"), -180, 60)
	addRoom(t, tx, pendingID, "empty")
	page := workbench(t, s, asStaff, "?view=expiring", 9, "D", "G", "C", "H", "A2", "A10", "A1", "F", "E")
	for i, days := range []int{-90, -1, 0, 30, 60, 60, 60, -120, -91} {
		l := page.Items[i].Lease
		want := []apigen.WorkbenchLeaseStatus{"expired", "expired", "active", "upcoming", "active", "active", "active", "expired", "expired"}
		if l == nil || l.DaysToEnd != days || l.Status != want[i] || l.HasNext {
			t.Errorf("row %d got %+v, want %s, %d days without successor", i, l, want[i], days)
		}
	}
	workbench(t, s, asAdmin, "?view=expiring&propertyId="+pendingID, 7, "D", "G", "C", "A2", "A10", "F", "E")
	workbench(t, s, asStaff, "?view=expiring&pageSize=3&page=4", 9)
}

func TestLEASE_038_WorkbenchVacant(t *testing.T) {
	tx, s := workbenchServer(t)
	addRooms(t, tx, pendingID, "A10", "A2")
	addRoom(t, tx, activeID, "1")
	addRoom(t, tx, inactiveID, "2")
	inactive := addRoom(t, tx, pendingID, "B")
	if _, err := tx.Exec(t.Context(), "UPDATE leasing_room SET status='inactive' WHERE id=$1", inactive); err != nil {
		t.Fatal(err)
	}
	addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, "C"), 1, 90)
	addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, "D"), 0, 90)
	addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, "E"), -30, -1)
	page := workbench(t, s, asStaff, "?view=all", 8, "A2", "A10", "B", "C", "D", "E", "2", "1")
	if page.Items[2].Room.Status != "inactive" {
		t.Errorf("expected inactive room, got %+v", page.Items[2])
	}
	workbench(t, s, asStaff, "?view=vacant", 3, "A2", "A10", "1")
	workbench(t, s, asStaff, "?view=vacant&propertyId="+pendingID, 2, "A2", "A10")
	workbench(t, s, asStaff, "?view=vacant&propertyId="+inactiveID, 0)
}

func TestLEASE_037_WorkbenchSearchLeases(t *testing.T) {
	tx, s := workbenchServer(t)
	room := addRoom(t, tx, pendingID, "A101")
	old := addWorkbenchLease(t, tx, room, -30, -1)
	next := addWorkbenchLease(t, tx, room, 1, 90)
	if _, err := tx.Exec(t.Context(), "INSERT INTO leasing_party(id, category, name) VALUES ($1, 'person', 'Alice Chen')", activeID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), "UPDATE leasing_lease SET tenant_id=$1 WHERE id=$2", activeID, next); err != nil {
		t.Fatal(err)
	}
	addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, "B102"), 0, 60)

	for _, query := range []string{"?q=a10", "?roomId=" + room} {
		page := workbench(t, s, asStaff, query, 2, "A101", "A101")
		first, second := page.Items[0].Lease, page.Items[1].Lease
		if first == nil || first.Id.String() != old || first.Status != "expired" || !first.HasNext ||
			second == nil || second.Id.String() != next || second.Status != "upcoming" || second.HasNext {
			t.Errorf("%s: expected expired then upcoming, got %+v and %+v", query, first, second)
		}
	}
	for query, total := range map[string]int{"?q=LiCe": 1, "?q=A101&pageSize=1&page=2": 2} {
		page := workbench(t, s, asStaff, query, total, "A101")
		if l := page.Items[0].Lease; l == nil || l.Id.String() != next {
			t.Errorf("%s: expected new lease, got %+v", query, l)
		}
	}
	workbench(t, s, asStaff, "?q=A101&pageSize=1&page=3", 2)
	workbench(t, s, asStaff, "?q=王", 2, "A101", "B102")
	page := workbench(t, s, asStaff, "?roomId="+room+"&q=王", 1, "A101")
	if l := page.Items[0].Lease; l == nil || l.Id.String() != old || !l.HasNext {
		t.Errorf("expected old lease with successor, got %+v", l)
	}
}

func TestLEASE_037_WorkbenchEmptyQuery(t *testing.T) {
	tx, s := workbenchServer(t)
	room := addRoom(t, tx, pendingID, "101")
	addWorkbenchLease(t, tx, room, -30, -1)
	addWorkbenchLease(t, tx, room, 1, 90)
	addRoom(t, tx, pendingID, "102")

	want := workbench(t, s, asStaff, "", 2, "101", "102")
	got := workbench(t, s, asStaff, "?q=", 2, "101", "102")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("empty query returned %+v, want %+v", got, want)
	}
}

func TestLEASE_037_WorkbenchPhoneSearch(t *testing.T) {
	tx, s := workbenchServer(t)
	room := addRoom(t, tx, pendingID, "101")
	previous := addWorkbenchLease(t, tx, room, -30, -1)
	if _, err := tx.Exec(t.Context(), "UPDATE leasing_lease SET tenant_id=$1 WHERE id=$2", adminID, previous); err != nil {
		t.Fatal(err)
	}
	matching := addWorkbenchLease(t, tx, room, 0, 60)
	addRoom(t, tx, pendingID, "102")
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_party_phone(party_id, position, number)
		VALUES ($1, 1, '02-12345678#90'), ($1, 2, '0912-345-678')`, inactiveID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"02-1234", "021234", "7890", "67+8%2390", "5678", "0912"} {
		page := workbench(t, s, asStaff, "?q="+q, 1, "101")
		if lease := page.Items[0].Lease; lease == nil || lease.Id.String() != matching {
			t.Errorf("q=%s: got %+v, want lease %s", q, lease, matching)
		}
	}
	for _, q := range []string{"678", "6-78", "x5678", "56.78", "---%23"} {
		workbench(t, s, asStaff, "?q="+q, 0)
	}
}

func TestLEASE_038_WorkbenchSearchWithoutLease(t *testing.T) {
	tx, s := workbenchServer(t)
	room := addRoom(t, tx, pendingID, "A%1")
	addRooms(t, tx, pendingID, "A_1", `A\1`, "A21")
	for _, query := range []string{"?q=%25", "?roomId=" + room, "?view=vacant&q=%25"} {
		page := workbench(t, s, asStaff, query, 1, "A%1")
		if page.Items[0].Lease != nil {
			t.Errorf("%s: unexpected lease %+v", query, page.Items[0].Lease)
		}
	}
	workbench(t, s, asStaff, "?q=_", 1, "A_1")
	workbench(t, s, asStaff, "?q=%5C", 1, `A\1`)
	workbench(t, s, asStaff, "?roomId="+room+"&q=_", 0)
}
