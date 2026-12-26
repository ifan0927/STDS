//go:build integration

package server_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
)

func expectRoomDeleted(t *testing.T, s contractServer, id string) {
	t.Helper()
	req, rec := s.send(deleteRoom(asAdmin, id))
	if rec.Code != 204 {
		t.Fatalf("DELETE room %s = %d %s, want 204", id, rec.Code, rec.Body)
	}
	wantEmptyDelete(t, rec.Body.Bytes())
	loadContract(t).validate(t, req, rec)
}

func TestLEASE_025_DeleteRoomCascadeAndAudit(t *testing.T) {
	ctx := t.Context()
	tx, s := roomFacilityServer(t)
	create := withFacilities(t, createRoom(asStaff, "new-room", pendingID, "101", "suite"), activeID, inactiveID)
	room := roomResponse(t, s, create, 201)
	if room.Status != "rentable" || len(room.Rents) != 1 || len(room.Facilities) != 2 {
		t.Fatalf("unexpected initial room: %+v", room)
	}
	id := room.Id.String()
	// Include another room using the same equipment to catch unscoped deletes.
	other := roomResponse(t, s, withFacilities(t, createRoom(asStaff, "other-room", pendingID, "102", "suite"), activeID), 201)
	related := func() string {
		t.Helper()
		var snapshot string
		err := tx.QueryRow(ctx, `SELECT jsonb_build_array(to_jsonb(p),
			(SELECT jsonb_agg(f ORDER BY f.id) FROM leasing_facility f WHERE f.id IN ($2, $3)))::text
			FROM leasing_property p WHERE p.id = $1`, pendingID, activeID, inactiveID).Scan(&snapshot)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := related()
	var lastAudit int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&lastAudit); err != nil {
		t.Fatal(err)
	}
	expectRoomDeleted(t, s, id)
	var rooms, rents, selections int
	err := tx.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM leasing_room WHERE id = $1),
		(SELECT count(*) FROM leasing_room_rent WHERE room_id = $1),
		(SELECT count(*) FROM leasing_room_facility WHERE room_id = $1)`, id).Scan(&rooms, &rents, &selections)
	if err != nil || rooms != 0 || rents != 0 || selections != 0 {
		t.Errorf("remaining rooms, rents, selections = %d %d %d, %v, want 0 0 0", rooms, rents, selections, err)
	}
	if after := related(); after != before {
		t.Errorf("property or facilities changed: %s, want %s", after, before)
	}
	checkRoomReads(t, s, asStaff, other)
	req, rec := s.send(deleteRoom(asAdmin, id))
	checkRefusal(t, rec, 404, domain.ErrRoomNotFound, false)
	loadContract(t).validate(t, req, rec)
	var total, matching int
	err = tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1
		AND action = 'leasing.room.delete' AND target_type = 'room' AND target_id = $2)
		FROM platform_audit_log WHERE id > $3`, adminID, id, lastAudit).Scan(&total, &matching)
	if err != nil || total != 1 || matching != 1 {
		t.Errorf("audits = %d, matching = %d, %v, want one targeting only the room ID", total, matching, err)
	}
}

func TestLEASE_025_DeleteMissingRoom(t *testing.T) {
	_, s := roomTestServer(t)
	req, rec := s.send(deleteRoom(asAdmin, unknownID))
	checkRefusal(t, rec, 404, domain.ErrRoomNotFound, false)
	loadContract(t).validate(t, req, rec)
}

func TestLEASE_025_DeleteInactiveRoomAndReuseNumber(t *testing.T) {
	_, s := roomTestServer(t)
	first := roomResponse(t, s, createRoom(asAdmin, "first", pendingID, "101", "suite"), 201)
	id := first.Id.String()
	if got := roomResponse(t, s, roomCommand(asAdmin, id, "deactivate"), 200); got.Status != "inactive" {
		t.Fatalf("status = %s, want inactive", got.Status)
	}
	expectRoomDeleted(t, s, id)
	second := roomResponse(t, s, createRoom(asAdmin, "second", pendingID, "101", "suite"), 201)
	if second.Id == first.Id || second.PropertyId.String() != pendingID || second.Number != "101" {
		t.Fatalf("want a new room 101 on the same property, got %+v", second)
	}
	checkRoomReads(t, s, asAdmin, second)
}

func TestLEASE_014_DeleteRoomAfterPropertyEnd(t *testing.T) {
	tx, s := roomTestServer(t)
	id := addRoom(t, tx, inactiveID, "101")
	expectRoomDeleted(t, s, id)
	var status string
	var remaining int
	err := tx.QueryRow(t.Context(), `SELECT status, (SELECT count(*) FROM leasing_room WHERE id = $2)
		FROM leasing_property WHERE id = $1`, inactiveID, id).Scan(&status, &remaining)
	if err != nil || status != "ended" || remaining != 0 {
		t.Errorf("property status = %s, rooms = %d, %v, want ended and 0", status, remaining, err)
	}
}

func TestLEASE_025_DeleteLastRoomUnblocksProperty(t *testing.T) {
	tx, s := existingProperty(t)
	id := addRoom(t, tx, pendingID, "101")
	check := func(hasRooms bool) {
		t.Helper()
		checkListAndViewActions(t, s, asAdmin, "/properties", []string{pendingID}, func(item actionResponse) {
			checkPropertyRoomActions(t, item, asAdmin, false, hasRooms)
		})
	}
	check(true)
	expectRoomDeleted(t, s, id)
	check(false)
	req, rec := s.send(deleteProperty(asAdmin, pendingID))
	if rec.Code != 204 {
		t.Fatalf("delete property after last room = %d %s, want 204", rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	_, missing := s.send(viewProperty(asAdmin, pendingID))
	checkRefusal(t, missing, 404, domain.ErrPropertyNotFound, false)
}

func TestLEASE_025_RoomDeleteActions(t *testing.T) {
	tx, s := roomTestServer(t)
	rentable := addRoom(t, tx, pendingID, "101")
	inactive := addRoom(t, tx, inactiveID, "102")
	roomResponse(t, s, roomCommand(asStaff, inactive, "deactivate"), 200)
	for _, actor := range []string{asAdmin, asStaff} {
		t.Run(actor, func(t *testing.T) {
			checkListAndViewActions(t, s, actor, "/rooms", []string{rentable, inactive}, func(item actionResponse) {
				next := "leasing.room.deactivate"
				if item.ID == inactive {
					next = "leasing.room.restore"
				}
				allowed := []string{"leasing.room.update", next}
				if actor == asAdmin {
					allowed = append(allowed, "leasing.room.delete")
				}
				item.check(t, allowed)
			})
		})
	}
}
