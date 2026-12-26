//go:build integration

package server_test

import (
	"encoding/json"
	"slices"
	"testing"
)

type blockedAction struct {
	Action, Reason string
}

type actionResponse struct {
	ID             string
	AllowedActions []string
	BlockedActions []blockedAction
}

func (item actionResponse) check(t *testing.T, allowed []string, blocked ...blockedAction) {
	t.Helper()
	if !slices.Equal(item.AllowedActions, allowed) || item.BlockedActions == nil || !slices.Equal(item.BlockedActions, blocked) {
		t.Errorf("%+v, want allowedActions %v and blockedActions %v (both required)", item, allowed, blocked)
	}
	for _, b := range item.BlockedActions {
		if slices.Contains(item.AllowedActions, b.Action) {
			t.Errorf("%s has %s in both allowedActions and blockedActions", item.ID, b.Action)
		}
	}
}

func checkListAndViewActions(t *testing.T, s contractServer, actor, path string, ids []string, check func(actionResponse)) {
	t.Helper()
	_, rec := s.send(contractRequest{method: "GET", path: path, actor: actor})
	var page struct{ Items []actionResponse }
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != len(ids) {
		t.Fatalf("list %s = %d %s, want %v", path, rec.Code, rec.Body, ids)
	}
	for _, id := range ids {
		i := slices.IndexFunc(page.Items, func(item actionResponse) bool { return item.ID == id })
		if i < 0 {
			t.Fatalf("%s missing from %s", id, rec.Body)
		}
		check(page.Items[i])
		_, view := s.send(contractRequest{method: "GET", path: path + "/" + id, actor: actor})
		var item actionResponse
		if view.Code != 200 || json.Unmarshal(view.Body.Bytes(), &item) != nil || item.ID != id {
			t.Fatalf("view %s/%s = %d %s", path, id, view.Code, view.Body)
		}
		check(item)
	}
}

func TestLEASE_007_PartyBlockedActions(t *testing.T) {
	for _, status := range []string{"managed", "ended"} {
		for _, actor := range []string{asAdmin, asStaff} {
			t.Run(status+"/"+actor, func(t *testing.T) {
				tx, s := propertyWithContact(t, status)
				if _, err := tx.Exec(t.Context(), "INSERT INTO leasing_party(id, category, name) VALUES ($1, 'person', '李華')", activeID); err != nil {
					t.Fatal(err)
				}
				check := func(item actionResponse) {
					if actor == asAdmin && item.ID != activeID {
						item.check(t, []string{"leasing.party.update"}, blockedAction{"leasing.party.delete", partyInUseReason})
					} else {
						item.check(t, partyActionsFor(actor))
					}
				}
				checkListAndViewActions(t, s, actor, "/parties", []string{adminID, inactiveID, activeID}, check)
				_, rec := s.send(updateParty(actor, inactiveID, `{"category":"person","name":"王明","phones":["8"]}`))
				var updated actionResponse
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &updated) != nil || updated.ID != inactiveID {
					t.Fatalf("update = %d %s", rec.Code, rec.Body)
				}
				check(updated)
			})
		}
	}
}

func TestLEASE_015_PropertyBlockedActions(t *testing.T) {
	tx, s := propertyWithContact(t, "managed")
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, address, landlord_id, status)
		VALUES ($1, '公園', '二號', $2, 'ended')`, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{asAdmin, asStaff} {
		t.Run(actor, func(t *testing.T) {
			checkListAndViewActions(t, s, actor, "/properties", []string{pendingID, activeID}, func(item actionResponse) {
				next := "leasing.property.end"
				if item.ID == activeID {
					next = "leasing.property.restore"
				}
				want := []string{"leasing.property.update", next}
				var blocked []blockedAction
				if item.ID == activeID {
					blocked = append(blocked, blockedAction{"leasing.room.create", propertyEnded.Message})
				} else {
					want = append(want, "leasing.room.create")
				}
				if actor == asAdmin {
					want = append(want, "leasing.property.delete")
				}
				item.check(t, want, blocked...)
			})
		})
	}
}
