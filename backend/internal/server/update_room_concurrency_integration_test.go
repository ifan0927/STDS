//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestLEASE_016_UpdateRoomLockThenRead(t *testing.T) {
	s, trace := tracePropertyRooms(t)
	items := roomList(t, s, "?propertyId="+pendingID).Items
	if len(items) != 1 {
		t.Fatalf("want one room, got %v", items)
	}
	id := items[0]["id"].(string)
	trace.statements = nil
	_, rec := s.send(updateRoom(asStaff, id, "102"))
	if rec.Code != 200 {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}

	// Only the immutable property ID can be read before the two locks.
	q := trace.statements
	lookup := regexp.MustCompile(`\bselect (?:\w+\.)?property_id from leasing_room\b`)
	lockRoom := regexp.MustCompile(`\bselect (?:\w+\.)?id from leasing_room\b.* for update\b`)
	if len(q) < 2 || !lookup.MatchString(q[0]) || strings.Contains(q[0], "for update") || !lockPropertyID.MatchString(q[1]) {
		t.Fatalf("want property ID lookup then ID-only property lock, got %q", q)
	}
	var locked, read, checked, written bool
	for _, sql := range q[2:] {
		switch {
		case lockRoom.MatchString(sql):
			locked = true
		case strings.Contains(sql, "update leasing_room "):
			if !read || !checked {
				t.Fatalf("room write before separate read and conflict check: %q", q)
			}
			written = true
		case strings.Contains(sql, "leasing_room"):
			if !locked {
				t.Fatalf("room access before ID-only lock: %q", q)
			}
			if strings.Contains(sql, "from leasing_room ") && strings.Contains(sql, "status") {
				read = true
			}
			if strings.Contains(sql, "from leasing_room ") && strings.Contains(sql, "lower(") {
				checked = true
			}
		}
	}
	if !written {
		t.Errorf("missing room update: %q", q)
	}
}

func TestLEASE_016_ConcurrentRoomUpdates(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	property := managedRoomProperty(t, pool)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO leasing_room(property_id, number, type)
		VALUES ($1, '101', 'suite') RETURNING id`, property).Scan(&id); err != nil {
		t.Fatal(err)
	}
	first := roomUpdateWith(t, updateRoom(asStaff, id, "A2"), map[string]any{
		"type": "shared", "floor": "2F", "areaHundredths": 1000, "note": "甲",
		"rents": []any{rentInput("annual", 8000, 23), rentInput("monthly", 9000, 2)},
	})
	second := roomUpdateWith(t, updateRoom(asAdmin, id, "B3"), map[string]any{
		"type": "house", "floor": "3F", "note": "乙",
		"rents": []any{rentInput("monthly", 9500, 1), rentInput("quarterly", 9200, 6)},
	})
	// Commit the first PUT only after PostgreSQL reports the second is blocked.
	rec := runBlockedPropertyRequest(t, ctx, pool, first, second, 200, "")
	want := map[string]any{
		"hasMeter":     true,
		"voidedLeases": []any{},
		"id":           id, "propertyId": property, "propertyDisplayName": "河岸", "number": "B3", "type": "house",
		"floor": "3F", "note": "乙", "status": "rentable", "facilities": []any{},
		"rents":          []any{roomRent("quarterly", 9200, 6, 27600), roomRent("monthly", 9500, 1, 4750)},
		"allowedActions": []any{"leasing.room.update", "leasing.room.deactivate"}, "blockedActions": []any{},
	}
	staffActions := want["allowedActions"].([]any)
	want["allowedActions"] = append(staffActions, "leasing.room.delete")
	var got map[string]any
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("second PUT = %d %s, want %v", rec.Code, rec.Body, want)
	}
	want["allowedActions"] = staffActions
	if stored := roomView(t, facilityServer(t, pool, pool), asStaff, id); !reflect.DeepEqual(stored, want) {
		t.Errorf("stored = %v, want entire second update %v", stored, want)
	}
}
