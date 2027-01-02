//go:build integration

package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_017_CreateRoomDefaultsReplayAndAudit(t *testing.T) {
	ctx := t.Context()
	tx, s := roomTestServer(t)
	var before int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
		t.Fatal(err)
	}
	number := "Ab" + strings.Repeat("房", 18)
	r := createRoom(asStaff, "new-room", pendingID, " 　"+number+"　 ", "parking")
	req, rec := s.send(r)
	var got map[string]any
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	id, ok := got["id"].(string)
	if !ok || id == "" {
		t.Fatalf("missing room ID: %s", rec.Body)
	}
	want := map[string]any{
		"hasMeter":     true,
		"voidedLeases": []any{},
		"id":           id, "propertyId": pendingID, "propertyDisplayName": "大明", "number": number, "type": "parking",
		"floor": "", "status": "rentable", "rents": []any{roomRent("monthly", 8000, 2, 8000)}, "facilities": []any{}, "note": "",
		"allowedActions": []any{"leasing.room.update", "leasing.room.deactivate"}, "blockedActions": []any{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("new room = %v, want %v", got, want)
	}
	if stored := roomView(t, s, asStaff, id); !reflect.DeepEqual(stored, got) {
		t.Errorf("GET = %v, want POST response %v", stored, got)
	}
	_, again := s.send(r)
	if again.Code != 201 || again.Body.String() != rec.Body.String() {
		t.Errorf("replay = %d %s, want 201 %s", again.Code, again.Body, rec.Body)
	}
	var total, matching int
	err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1
		AND action = 'leasing.room.create' AND target_type = 'room' AND target_id = $2)
		FROM platform_audit_log WHERE id > $3`, activeID, id, before).Scan(&total, &matching)
	if err != nil || total != 1 || matching != 1 {
		t.Errorf("audits = %d, matching = %d, %v, want one audit targeting only the room ID", total, matching, err)
	}
}

func wantRoomError(t *testing.T, rec *httptest.ResponseRecorder, status int, want apigen.FieldError) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("got %d %s, want %d", rec.Code, rec.Body, status)
	}
	p := decodeProblem(t, rec)
	if p.Status != status || p.Code != want.Code || p.Title != want.Message ||
		p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{want}) {
		t.Errorf("got %s, want only %v", rec.Body, want)
	}
}

var numberTaken = apigen.FieldError{
	Field: "number", Code: "leasing.room_number_taken", Message: "這個物業已有相同的房號",
}

var propertyEnded = apigen.FieldError{
	Field: "propertyId", Code: "leasing.room_property_ended", Message: "此物業已結束代管，不能新增房間",
}

func TestLEASE_017_RoomNumberUniqueness(t *testing.T) {
	tx, s := roomTestServer(t)
	addRooms(t, tx, pendingID, "Ab1")
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_room(property_id, number, type, status)
		VALUES ($1, 'B2', 'shared', 'inactive')`, pendingID); err != nil {
		t.Fatal(err)
	}
	c := loadContract(t)
	for i, number := range []string{"Ab1", "aB1", " 　Ab1　 ", "B2"} {
		t.Run(number, func(t *testing.T) {
			req, rec := s.send(createRoom(asAdmin, "duplicate"+strconv.Itoa(i), pendingID, number, "suite"))
			wantRoomError(t, rec, 409, numberTaken)
			c.validate(t, req, rec)
		})
	}
	for _, tc := range []struct{ key, property, number string }{
		{"full-width", pendingID, "Ａｂ1"},
		{"other-property", activeID, "Ab1"},
	} {
		req, rec := s.send(createRoom(asAdmin, tc.key, tc.property, tc.number, "suite"))
		c.validate(t, req, rec)
		var room apigen.Room
		if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &room) != nil ||
			room.Number != tc.number || room.PropertyId.String() != tc.property {
			t.Errorf("%s = %d %s, want 201 with the requested property and number", tc.key, rec.Code, rec.Body)
		}
	}
}

func TestLEASE_051_RoomMeterRoundTrip(t *testing.T) {
	_, s := roomTestServer(t)
	req, rec := s.send(roomWithDetails(t, pendingID, "101", map[string]any{"hasMeter": false}))
	loadContract(t).validate(t, req, rec)
	var room struct{ ID string }
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &room) != nil || room.ID == "" {
		t.Fatalf("create suite without a meter = %d %s", rec.Code, rec.Body)
	}
	wantRoomWithoutMeter(t, rec.Body.Bytes())
	if got := roomView(t, s, asStaff, room.ID)["hasMeter"]; got != false {
		t.Fatalf("stored hasMeter = %v, want false", got)
	}
	for _, want := range []bool{true, false} {
		r := roomUpdateWith(t, updateRoom(asStaff, room.ID, "101"), map[string]any{"hasMeter": want})
		if got := savedRoom(t, s, room.ID, r)["hasMeter"]; got != want {
			t.Errorf("updated hasMeter = %v, want %t", got, want)
		}
	}
}
