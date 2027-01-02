//go:build integration

package server_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"stds/backend/internal/apigen"
)

func savedRoom(t *testing.T, s contractServer, id string, r contractRequest) map[string]any {
	t.Helper()
	req, rec := s.send(r)
	loadContract(t).validate(t, req, rec)
	var got map[string]any
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got["id"] != id {
		t.Fatalf("PUT = %d %s, want updated room %s", rec.Code, rec.Body, id)
	}
	if stored := roomView(t, s, r.actor, id); !reflect.DeepEqual(stored, got) {
		t.Errorf("GET = %v, want PUT response %v", stored, got)
	}
	return got
}

func TestLEASE_016_ReplaceRoomAndAudit(t *testing.T) {
	ctx := t.Context()
	tx, s := roomTestServer(t)
	id := addRoom(t, tx, pendingID, "101")
	var before int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
		t.Fatal(err)
	}
	r := roomUpdateWith(t, updateRoom(asStaff, id, " 　Ab2　 "), map[string]any{
		"type": "apartment", "floor": " 　2F　 ", "areaHundredths": 1250, "note": " 朝南\n近電梯 ",
	})
	want := map[string]any{
		"hasMeter":     true,
		"voidedLeases": []any{},
		"id":           id, "propertyId": pendingID, "propertyDisplayName": "大明", "number": "Ab2", "type": "apartment",
		"floor": "2F", "areaHundredths": float64(1250), "note": " 朝南\n近電梯 ", "status": "rentable",
		"rents": []any{roomRent("monthly", 8000, 2, 8000)}, "facilities": []any{},
		"allowedActions": []any{"leasing.room.update", "leasing.room.deactivate"}, "blockedActions": []any{},
	}
	if got := savedRoom(t, s, id, r); !reflect.DeepEqual(got, want) {
		t.Errorf("updated room = %v, want %v", got, want)
	}
	var total, matching int
	err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1
		AND action = 'leasing.room.update' AND target_type = 'room' AND target_id = $2)
		FROM platform_audit_log WHERE id > $3`, activeID, id, before).Scan(&total, &matching)
	if err != nil || total != 1 || matching != 1 {
		t.Errorf("audits = %d, matching = %d, %v, want one audit targeting only the room ID", total, matching, err)
	}

	want["number"], want["type"], want["floor"], want["note"] = "102", "suite", "", ""
	delete(want, "areaHundredths")
	want["allowedActions"] = append(want["allowedActions"].([]any), "leasing.room.delete")
	if got := savedRoom(t, s, id, updateRoom(asAdmin, id, "102")); !reflect.DeepEqual(got, want) {
		t.Errorf("omitted details = %v, want %v", got, want)
	}
	var cleared bool
	err = tx.QueryRow(ctx, `SELECT floor IS NULL AND area_hundredths IS NULL AND notes IS NULL
		FROM leasing_room WHERE id = $1 AND property_id = $2`, id, pendingID).Scan(&cleared)
	if err != nil || !cleared {
		t.Errorf("details cleared on original property = %t, %v", cleared, err)
	}
}

func TestLEASE_017_UpdateRoomNumber(t *testing.T) {
	tx, s := roomTestServer(t)
	id := addRoom(t, tx, pendingID, "Ab1")
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months)
		VALUES ($1, 'monthly', 8000, 2)`, id); err != nil {
		t.Fatal(err)
	}
	addRooms(t, tx, pendingID, "B2")
	addRooms(t, tx, activeID, "Ab1")
	for _, number := range []string{"Ab1", "aB1"} {
		got := savedRoom(t, s, id, updateRoom(asStaff, id, number))
		if got["number"] != number || got["propertyId"] != pendingID {
			t.Fatalf("want %q on original property, got %v", number, got)
		}
	}
	before := roomView(t, s, asStaff, id)
	req, rec := s.send(updateRoom(asStaff, id, " 　b2 "))
	loadContract(t).validate(t, req, rec)
	wantRoomError(t, rec, 409, numberTaken)
	if got := roomView(t, s, asStaff, id); !reflect.DeepEqual(got, before) {
		t.Errorf("conflict changed room from %v to %v", before, got)
	}
}

func TestLEASE_020_ReplaceRoomRents(t *testing.T) {
	ctx := t.Context()
	tx, s := roomTestServer(t)
	id := addRoom(t, tx, pendingID, "101")
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_room_rent
		(room_id, cycle, monthly_rent, billing_half_months, source_system, legacy_id)
		VALUES ($1, 'annual', 8000, 23, 'import', 'A1'),
		       ($1, 'quarterly', 8100, 6, NULL, NULL),
		       ($1, 'monthly', 9000, 2, NULL, NULL)`, id); err != nil {
		t.Fatal(err)
	}
	r := roomUpdateWith(t, updateRoom(asStaff, id, "102"), map[string]any{
		"rents": []any{rentInput("quarterly", 8200, 5), rentInput("annual", 8000, 23), rentInput("semiannual", 8400, 12)},
	})
	got := savedRoom(t, s, id, r)
	want := []any{roomRent("annual", 8000, 23, 92000), roomRent("semiannual", 8400, 12, 50400), roomRent("quarterly", 8200, 5, 20500)}
	if !reflect.DeepEqual(got["rents"], want) {
		t.Errorf("rents = %v, want %v", got["rents"], want)
	}
	var source, legacy string
	err := tx.QueryRow(ctx, `SELECT source_system, legacy_id FROM leasing_room_rent
		WHERE room_id = $1 AND cycle = 'annual'`, id).Scan(&source, &legacy)
	if err != nil || source != "import" || legacy != "A1" {
		t.Errorf("unchanged annual rent source = %q, %q, %v, want import, A1", source, legacy, err)
	}

	// Omitting rents cannot silently keep the old set or remove the last cycle.
	r.body = `{"number":"103","type":"suite","hasMeter":true}`
	req, rec := s.send(r)
	loadContract(t).validate(t, req, rec)
	wantRoomError(t, rec, 422, apigen.FieldError{Field: "rents", Code: "leasing.room_rents_required", Message: "至少填一種繳法"})
	if stored := roomView(t, s, asStaff, id); !reflect.DeepEqual(stored, got) {
		t.Errorf("rejected update changed room from %v to %v", got, stored)
	}
}

func TestUpdateRoomPreservesStatuses(t *testing.T) {
	for _, tc := range []struct {
		name, propertyID, propertyStatus, roomStatus string
	}{
		{"inactive room", pendingID, "managed", "inactive"},
		{"LEASE-014 ended property", inactiveID, "ended", "rentable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			tx, s := roomTestServer(t)
			var id string
			err := tx.QueryRow(ctx, `INSERT INTO leasing_room(property_id, number, type, status)
				VALUES ($1, '101', 'suite', $2) RETURNING id`, tc.propertyID, tc.roomStatus).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			got := savedRoom(t, s, id, updateRoom(asStaff, id, "102"))
			next := "leasing.room.deactivate"
			if tc.roomStatus == "inactive" {
				next = "leasing.room.restore"
			}
			if got["number"] != "102" || got["status"] != tc.roomStatus || got["propertyId"] != tc.propertyID ||
				!reflect.DeepEqual(got["allowedActions"], []any{"leasing.room.update", next}) {
				t.Errorf("unexpected update: %v", got)
			}
			var property, room string
			err = tx.QueryRow(ctx, `SELECT p.status, r.status FROM leasing_property p JOIN leasing_room r ON r.property_id = p.id
				WHERE p.id = $1 AND r.id = $2`, tc.propertyID, id).Scan(&property, &room)
			if err != nil || property != tc.propertyStatus || room != tc.roomStatus {
				t.Errorf("stored statuses = %s, %s, %v, want %s, %s", property, room, err, tc.propertyStatus, tc.roomStatus)
			}
		})
	}
}

func TestLEASE_016_UpdateRoomNotFound(t *testing.T) {
	_, s := roomTestServer(t)
	req, rec := s.send(updateRoom(asStaff, unknownID, "101"))
	loadContract(t).validate(t, req, rec)
	if rec.Code != 404 || decodeProblem(t, rec).Code != "leasing.room_not_found" {
		t.Errorf("PUT = %d %s, want 404 leasing.room_not_found", rec.Code, rec.Body)
	}
}
