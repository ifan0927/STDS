//go:build integration

package server_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// roomTestServer adds four properties. Two share the display name 大明:
// pendingID by its short name, inactiveID (ended) by its name. 王府 comes
// before 江景 in stroke order but after it in code point order.
func roomTestServer(t *testing.T) (pgx.Tx, contractServer) {
	t.Helper()
	tx, s := propertyTestServer(t)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, short_name, address, landlord_id, status)
		VALUES ($1, '林園', '大明', '一號', $5, 'managed'),
		       ($2, '大明', NULL, '二號', $5, 'ended'),
		       ($3, '王府', NULL, '三號', $5, 'managed'),
		       ($4, '江景', NULL, '四號', $5, 'managed')`,
		pendingID, inactiveID, adminID, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	return tx, s
}

func addRooms(t *testing.T, tx pgx.Tx, propertyID string, numbers ...string) {
	t.Helper()
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_room(property_id, number, type)
		SELECT $1, n, 'suite' FROM unnest($2::text[]) AS n`, propertyID, numbers); err != nil {
		t.Fatal(err)
	}
}

func TestRoomConstraints(t *testing.T) {
	ctx := t.Context()
	tx, _ := roomTestServer(t)
	var defaults bool
	err := tx.QueryRow(ctx, `INSERT INTO leasing_room(property_id, number, type) VALUES ($1, 'A1', 'suite')
		RETURNING floor IS NULL AND area_hundredths IS NULL AND status = 'rentable'`, pendingID).Scan(&defaults)
	if err != nil || !defaults {
		t.Fatalf("optional fields and status defaults = %t, %v", defaults, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_room(property_id, number, type, status)
		VALUES ($1, 'B1', 'shared', 'inactive')`, pendingID); err != nil {
		t.Fatal(err)
	}

	// try runs query in a savepoint and wants SQLSTATE code, or success when
	// code is empty.
	try := func(name, code, query string, args ...any) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			savepoint, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = savepoint.Rollback(ctx) }()
			_, err = savepoint.Exec(ctx, query, args...)
			var pgErr *pgconn.PgError
			switch {
			case code == "" && err != nil:
				t.Errorf("got %v, want the row stored", err)
			case code != "" && (!errors.As(err, &pgErr) || pgErr.Code != code):
				t.Errorf("got %v, want SQLSTATE %s", err, code)
			}
		})
	}
	const insert = `INSERT INTO leasing_room(property_id, number, type, floor, area_hundredths, status)
		VALUES ($1, $2, $3, $4, $5, $6)`
	const (
		property = iota
		number
		kind
		floor
		area
		status
	)
	// row is a valid room in pendingID with one column replaced.
	row := func(column int, value any) []any {
		r := []any{pendingID, "C1", "suite", "3F", 1250, "rentable"}
		r[column] = value
		return r
	}

	try("valid", "", insert, row(number, "C1")...)
	try("longest number", "", insert, row(number, strings.Repeat("號", 20))...)
	try("longest floor", "", insert, row(floor, strings.Repeat("樓", 10))...)
	try("no floor", "", insert, row(floor, nil)...)
	try("no area", "", insert, row(area, nil)...)
	try("smallest area", "", insert, row(area, 1)...)
	for _, value := range []string{"suite", "shared", "apartment", "house", "parking"} {
		try("type "+value, "", insert, row(kind, value)...)
	}
	try("inactive", "", insert, row(status, "inactive")...)
	other := row(property, inactiveID)
	other[number] = "A1"
	try("same number in another property", "", insert, other...)
	try("full-width number", "", insert, row(number, "Ａ１")...)

	try("missing property", "23502", insert, row(property, nil)...)
	try("unknown property", "23503", insert, row(property, unknownID)...)
	try("missing number", "23502", insert, row(number, nil)...)
	try("empty number", "23514", insert, row(number, "")...)
	try("long number", "23514", insert, row(number, strings.Repeat("號", 21))...)
	try("duplicate number", "23505", insert, row(number, "A1")...)
	try("duplicate number in another case", "23505", insert, row(number, "a1")...)
	try("number of an inactive room", "23505", insert, row(number, "b1")...)
	for _, value := range []string{" A", "A ", "　A", "A　", " 　 "} {
		try("padded number "+value, "23514", insert, row(number, value)...)
		try("padded floor "+value, "23514", insert, row(floor, value)...)
	}
	try("missing type", "23502", insert, row(kind, nil)...)
	try("unknown type", "23514", insert, row(kind, "other")...)
	try("missing status", "23502", insert, row(status, nil)...)
	try("unknown status", "23514", insert, row(status, "active")...)
	try("empty floor", "23514", insert, row(floor, "")...)
	try("long floor", "23514", insert, row(floor, strings.Repeat("樓", 11))...)
	try("zero area", "23514", insert, row(area, 0)...)
	try("negative area", "23514", insert, row(area, -1)...)
	try("delete a property with rooms", "23001", "DELETE FROM leasing_property WHERE id = $1", pendingID)
}

type roomPage struct {
	Items                 []map[string]any
	Page, PageSize, Total int
}

func roomList(t *testing.T, s contractServer, query string) roomPage {
	t.Helper()
	req, rec := s.send(contractRequest{method: "GET", path: "/rooms" + query, actor: asStaff})
	var page roomPage
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || page.Items == nil {
		t.Fatalf("GET /rooms%s = %d %s", query, rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	return page
}

// roomKeys returns "<property ID> <number>" for each room.
func roomKeys(page roomPage) []string {
	keys := []string{}
	for _, item := range page.Items {
		keys = append(keys, fmt.Sprint(item["propertyId"], " ", item["number"]))
	}
	return keys
}

func TestRoomListFields(t *testing.T) {
	ctx := t.Context()
	tx, s := roomTestServer(t)
	var bare, full string
	if err := tx.QueryRow(ctx, `INSERT INTO leasing_room(property_id, number, type)
		VALUES ($1, '101', 'suite') RETURNING id`, pendingID).Scan(&bare); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO leasing_room(property_id, number, type, floor, area_hundredths, status)
		VALUES ($1, '102', 'parking', 'B1', 1250, 'inactive') RETURNING id`, pendingID).Scan(&full); err != nil {
		t.Fatal(err)
	}
	room := func(id, number, kind, floor, status string) map[string]any {
		next := "leasing.room.deactivate"
		if status == "inactive" {
			next = "leasing.room.restore"
		}
		return map[string]any{
			"id": id, "propertyId": pendingID, "propertyDisplayName": "大明", "number": number, "type": kind,
			"floor": floor, "status": status, "allowedActions": []any{"leasing.room.update", next}, "blockedActions": []any{},
		}
	}
	want := []map[string]any{room(bare, "101", "suite", "", "rentable"), room(full, "102", "parking", "B1", "inactive")}
	want[1]["areaHundredths"] = float64(1250)
	page := roomList(t, s, "")
	if page.Page != 1 || page.PageSize != 20 || page.Total != 2 || !reflect.DeepEqual(page.Items, want) {
		t.Errorf("got %+v, want page 1 of size 20 with %+v", page, want)
	}
}

func TestRoomListOrderAndPages(t *testing.T) {
	tx, s := roomTestServer(t)
	addRooms(t, tx, activeID, "1")
	addRooms(t, tx, adminID, "2", "1")
	addRooms(t, tx, inactiveID, "3", "1")
	addRooms(t, tx, pendingID, "4", "2")
	if _, err := tx.Exec(t.Context(), `UPDATE leasing_room SET status = 'inactive'
		WHERE property_id = $1 AND number = '3'`, inactiveID); err != nil {
		t.Fatal(err)
	}
	// Sorting by name, or by display name without the property ID, would
	// put inactiveID first or mix the two 大明 properties.
	want := []string{
		pendingID + " 2", pendingID + " 4", inactiveID + " 1", inactiveID + " 3",
		adminID + " 1", adminID + " 2", activeID + " 1",
	}
	t.Run("no propertyId returns the rooms of every property", func(t *testing.T) {
		page := roomList(t, s, "")
		if got := roomKeys(page); !slices.Equal(got, want) || page.Total != len(want) {
			t.Fatalf("got %v, total %d, want %v", got, page.Total, want)
		}
		ended := page.Items[3]
		if ended["propertyDisplayName"] != "大明" || ended["status"] != "inactive" {
			t.Errorf("inactive room of the ended property = %v", ended)
		}
	})
	t.Run("pages neither repeat nor skip", func(t *testing.T) {
		var got []string
		for p := 1; p <= 4; p++ {
			page := roomList(t, s, fmt.Sprintf("?pageSize=3&page=%d", p))
			if page.Page != p || page.PageSize != 3 || page.Total != len(want) {
				t.Errorf("page %d = %+v, want total %d", p, page, len(want))
			}
			got = append(got, roomKeys(page)...)
		}
		if !slices.Equal(got, want) {
			t.Errorf("pages = %v, want %v", got, want)
		}
	})
	t.Run("propertyId returns one property", func(t *testing.T) {
		page := roomList(t, s, "?propertyId="+pendingID)
		if got := roomKeys(page); !slices.Equal(got, want[:2]) || page.Total != 2 {
			t.Errorf("got %v, total %d, want %v", got, page.Total, want[:2])
		}
		page = roomList(t, s, "?propertyId="+pendingID+"&pageSize=1&page=2")
		if got := roomKeys(page); !slices.Equal(got, want[1:2]) || page.Total != 2 {
			t.Errorf("second page = %v, total %d, want %v", got, page.Total, want[1:2])
		}
	})
	t.Run("unknown propertyId returns an empty list", func(t *testing.T) {
		if page := roomList(t, s, "?propertyId="+unknownID); len(page.Items) != 0 || page.Total != 0 {
			t.Errorf("got %+v, want no rooms", page)
		}
	})
}

func TestLEASE_023_RoomNumbersInNumericOrder(t *testing.T) {
	tx, s := roomTestServer(t)
	samples := []string{"車位10", "A10", "101", "2F-10", "車位2", "99", "A2", "2F-2"}
	addRooms(t, tx, adminID, samples...)
	var got []string
	for _, item := range roomList(t, s, "?propertyId="+adminID).Items {
		got = append(got, fmt.Sprint(item["number"]))
	}
	if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(samples))) {
		t.Fatalf("got %v, want every sample", got)
	}
	// Within each chain, comparing numbers decides the order.
	for _, chain := range [][]string{{"2F-2", "2F-10", "99", "101"}, {"A2", "A10"}, {"車位2", "車位10"}} {
		for i := 1; i < len(chain); i++ {
			if slices.Index(got, chain[i-1]) > slices.Index(got, chain[i]) {
				t.Errorf("got %v, want %s before %s", got, chain[i-1], chain[i])
			}
		}
	}
	// The owner chose und-u-kn: numbers starting with a digit come first,
	// then those starting with a Latin letter, then those starting with Chinese.
	if want := []string{"2F-2", "2F-10", "99", "101", "A2", "A10", "車位2", "車位10"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestUnknownRoomTypeAndStatus(t *testing.T) {
	for _, tc := range []struct{ name, drop, update string }{
		{"type", "ALTER TABLE leasing_room DROP CONSTRAINT leasing_room_type_check", "UPDATE leasing_room SET type = 'studio'"},
		{"status", "ALTER TABLE leasing_room DROP CONSTRAINT leasing_room_status_check", "UPDATE leasing_room SET status = 'archived'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := roomTestServer(t)
			addRooms(t, tx, pendingID, "1")
			// Drop the constraint only in this rolled-back transaction to
			// simulate a value introduced by a newer server.
			for _, query := range []string{tc.drop, tc.update} {
				if _, err := tx.Exec(t.Context(), query); err != nil {
					t.Fatal(err)
				}
			}
			_, rec := s.send(contractRequest{method: "GET", path: "/rooms", actor: asStaff})
			if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
				t.Errorf("unknown %s = %d %s, want 500 platform.internal", tc.name, rec.Code, rec.Body)
			}
		})
	}
}

func TestRoomSearch(t *testing.T) {
	tx, s := roomTestServer(t)
	created := map[string][]string{
		activeID:   {"203", "A1", "B 2", "1%", "1_2", `1\2`, "12"},
		adminID:    {"1203", "a10", "1;2"},
		inactiveID: {"203"},
		pendingID:  {"203", "Ａ1"},
	}
	var everyRoom []string
	for propertyID, numbers := range created {
		addRooms(t, tx, propertyID, numbers...)
		for _, number := range numbers {
			everyRoom = append(everyRoom, propertyID+" "+number)
		}
	}
	search := func(t *testing.T, query string, want ...string) {
		t.Helper()
		page := roomList(t, s, query)
		if got := roomKeys(page); !slices.Equal(got, want) || page.Total != len(want) {
			t.Errorf("GET /rooms%s = %v, total %d, want %v", query, got, page.Total, want)
		}
	}
	t.Run("no propertyId finds the same number in every property, in list order", func(t *testing.T) {
		// pendingID and inactiveID share the display name 大明; the ID breaks the tie.
		search(t, "?q=203", pendingID+" 203", inactiveID+" 203", adminID+" 1203", activeID+" 203")
	})
	t.Run("matches any part of the number, ignoring case", func(t *testing.T) {
		search(t, "?q=a1", adminID+" a10", activeID+" A1")
		search(t, "?q=A10", adminID+" a10")
		search(t, "?q=03", pendingID+" 203", inactiveID+" 203", adminID+" 1203", activeID+" 203")
	})
	t.Run("full-width letters differ from half-width ones", func(t *testing.T) {
		search(t, "?q=%EF%BC%A11", pendingID+" Ａ1")
	})
	t.Run("percent, underscore, backslash and semicolon are plain text", func(t *testing.T) {
		search(t, "?q=%25", activeID+" 1%")
		search(t, "?q=_", activeID+" 1_2")
		search(t, "?q=%5C", activeID+` 1\2`)
		search(t, "?q=1_", activeID+" 1_2")
		// Sent encoded: Go drops a query pair with a bare semicolon.
		search(t, "?q=%3B", adminID+" 1;2")
	})
	t.Run("combines with propertyId", func(t *testing.T) {
		search(t, "?propertyId="+activeID+"&q=2", activeID+" 1_2", activeID+` 1\2`, activeID+" 12", activeID+" 203", activeID+" B 2")
		search(t, "?propertyId="+adminID+"&q=A1", adminID+" a10")
		search(t, "?propertyId="+adminID+"&q=203", adminID+" 1203")
		search(t, "?propertyId="+pendingID+"&q=B")
	})
	t.Run("pages count only matches", func(t *testing.T) {
		page := roomList(t, s, "?q=203&pageSize=3&page=2")
		if got := roomKeys(page); !slices.Equal(got, []string{activeID + " 203"}) || page.Total != 4 {
			t.Errorf("got %v, total %d, want the fourth match of 4", got, page.Total)
		}
	})
	t.Run("an empty query lists every room, as on the customer list", func(t *testing.T) {
		got := roomKeys(roomList(t, s, "?q="))
		if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(everyRoom))) {
			t.Errorf("GET /rooms?q= = %v, want every room created: %v", got, everyRoom)
		}
		search(t, "?q=", roomKeys(roomList(t, s, ""))...)
	})
	t.Run("a query of spaces is matched as typed, as on the customer list", func(t *testing.T) {
		search(t, "?q=%20", activeID+" B 2")
		search(t, "?q=%20%20")
		search(t, "?q=%E3%80%80")
	})
}
