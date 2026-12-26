//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func concurrentRoomCommands(t *testing.T, first, second string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	property := managedRoomProperty(t, pool)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO leasing_room(property_id, number, type)
		VALUES ($1, '101', 'suite') RETURNING id`, property).Scan(&id); err != nil {
		t.Fatal(err)
	}
	request := func(actor, verb string) contractRequest {
		if verb == "update" {
			return roomUpdateWith(t, updateRoom(actor, id, "102"), map[string]any{"floor": "2F", "note": "朝南"})
		}
		return roomCommand(actor, id, verb)
	}
	// Hold the first transaction until PostgreSQL confirms the second is waiting.
	rec := runBlockedPropertyRequest(t, ctx, pool, request(asStaff, first), request(asAdmin, second), 200, "")
	stored := roomView(t, facilityServer(t, pool, pool), asStaff, id)
	if stored["id"] != id || stored["status"] != "inactive" ||
		!reflect.DeepEqual(stored["allowedActions"], []any{"leasing.room.update", "leasing.room.restore"}) {
		t.Fatalf("want committed deactivation of %s, got %v", id, stored)
	}
	return rec, stored
}

func TestLEASE_024_ConcurrentRoomDeactivations(t *testing.T) {
	rec, _ := concurrentRoomCommands(t, "deactivate", "deactivate")
	wantRoomStateError(t, rec)
}

func TestLEASE_024_ConcurrentRoomUpdateAndDeactivation(t *testing.T) {
	for _, tc := range []struct{ first, second string }{{"deactivate", "update"}, {"update", "deactivate"}} {
		t.Run(tc.first+" first", func(t *testing.T) {
			rec, stored := concurrentRoomCommands(t, tc.first, tc.second)
			// The second request is by the admin, the stored room was read as staff.
			stored["allowedActions"] = append(stored["allowedActions"].([]any), "leasing.room.delete")
			var got map[string]any
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got, stored) ||
				stored["number"] != "102" || stored["floor"] != "2F" || stored["note"] != "朝南" ||
				!reflect.DeepEqual(stored["rents"], []any{roomRent("monthly", 8000, 2, 8000)}) {
				t.Errorf("%s = %d %s, want both changes in response and storage, stored = %v", tc.second, rec.Code, rec.Body, stored)
			}
		})
	}
}
