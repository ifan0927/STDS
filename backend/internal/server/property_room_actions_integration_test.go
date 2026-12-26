//go:build integration

package server_test

import (
	"encoding/json"
	"slices"
	"testing"
)

func checkPropertyRoomActions(t *testing.T, item actionResponse, actor string, ended, hasRooms bool) {
	t.Helper()
	allowed := []string{"leasing.property.update"}
	var blocked []blockedAction
	if ended {
		allowed = append(allowed, "leasing.property.restore")
		blocked = append(blocked, blockedAction{"leasing.room.create", propertyEnded.Message})
	} else {
		allowed = append(allowed, "leasing.property.end", "leasing.room.create")
	}
	if actor == asAdmin {
		if hasRooms {
			blocked = append(blocked, blockedAction{"leasing.property.delete", propertyInUseReason})
		} else {
			allowed = append(allowed, "leasing.property.delete")
		}
	}
	// Either order is valid when both actions are blocked.
	if len(item.BlockedActions) == 2 && item.BlockedActions[0].Action == "leasing.property.delete" {
		slices.Reverse(item.BlockedActions)
	}
	item.check(t, allowed, blocked...)
}

func TestLEASE_015_PropertyListAndViewWithRooms(t *testing.T) {
	tx, s := roomTestServer(t)
	if _, err := tx.Exec(t.Context(), "UPDATE leasing_property SET status = 'ended' WHERE id = $1", activeID); err != nil {
		t.Fatal(err)
	}
	addRooms(t, tx, pendingID, "101", "102")
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_room(property_id, number, type, status)
		VALUES ($1, '101', 'suite', 'inactive')`, inactiveID); err != nil {
		t.Fatal(err)
	}
	ids := []string{pendingID, inactiveID, adminID, activeID}
	for _, actor := range []string{asStaff, asAdmin} {
		t.Run(actor, func(t *testing.T) {
			checkListAndViewActions(t, s, actor, "/properties", ids, func(item actionResponse) {
				ended := item.ID == inactiveID || item.ID == activeID
				hasRooms := item.ID == pendingID || item.ID == inactiveID
				checkPropertyRoomActions(t, item, actor, ended, hasRooms)
			})
		})
	}
}

func TestLEASE_014_PropertyWriteActions(t *testing.T) {
	for _, actor := range []string{asStaff, asAdmin} {
		for _, rooms := range []string{"empty", "occupied"} {
			t.Run(actor+"/"+rooms, func(t *testing.T) {
				tx, s := propertyTestServer(t)
				addPropertyPhone(t, tx, adminID)
				c := loadContract(t)
				write := func(r contractRequest, status int) actionResponse {
					t.Helper()
					req, rec := s.send(r)
					var item actionResponse
					if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.ID == "" {
						t.Fatalf("%s %s = %d %s, want %d and property", r.method, r.path, rec.Code, rec.Body, status)
					}
					c.validate(t, req, rec)
					return item
				}
				created := write(createProperty(actor, "new", "河岸", "一號", adminID), 201)
				checkPropertyRoomActions(t, created, actor, false, false)
				id := created.ID
				hasRooms := rooms == "occupied"
				if hasRooms {
					addRooms(t, tx, id, "101")
				}
				for _, step := range []struct {
					request contractRequest
					ended   bool
				}{
					{updateProperty(actor, id, "河岸", "二號", adminID), false},
					{propertyCommand(actor, id, "end"), true},
					{updateProperty(actor, id, "河岸", "三號", adminID), true},
					{propertyCommand(actor, id, "restore"), false},
				} {
					item := write(step.request, 200)
					if item.ID != id {
						t.Fatalf("%s returned %s, want %s", step.request.path, item.ID, id)
					}
					checkPropertyRoomActions(t, item, actor, step.ended, hasRooms)
				}
			})
		}
	}
}

func TestLEASE_014_BlockedRoomCreationReason(t *testing.T) {
	_, s := propertyWithContact(t, "ended")
	item := propertyResponse(t, s, viewProperty(asStaff, pendingID), 200)
	_, rec := s.send(createRoom(asStaff, "ended", pendingID, "101", "suite"))
	wantRoomError(t, rec, 409, propertyEnded)
	if len(item.BlockedActions) != 1 || item.BlockedActions[0].Action != "leasing.room.create" ||
		item.BlockedActions[0].Reason != decodeProblem(t, rec).Title {
		t.Errorf("blocked actions = %v, want room creation with the reason from %s", item.BlockedActions, rec.Body)
	}
}

func TestLEASE_015_BlockedPropertyDeletionReason(t *testing.T) {
	tx, s := existingProperty(t)
	addRooms(t, tx, pendingID, "101")
	item := propertyResponse(t, s, viewProperty(asAdmin, pendingID), 200)
	_, rec := s.send(deleteProperty(asAdmin, pendingID))
	wantPropertyInUse(t, rec)
	if len(item.BlockedActions) != 1 || item.BlockedActions[0].Action != "leasing.property.delete" ||
		item.BlockedActions[0].Reason != decodeProblem(t, rec).Title {
		t.Errorf("blocked actions = %v, want deletion with the reason from %s", item.BlockedActions, rec.Body)
	}
}
