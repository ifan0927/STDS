//go:build integration

package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

func roomResponse(t *testing.T, s contractServer, r contractRequest, status int) apigen.Room {
	t.Helper()
	req, rec := s.send(r)
	var got apigen.Room
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("%s %s = %d %s, want %d with room", r.method, r.path, rec.Code, rec.Body, status)
	}
	loadContract(t).validate(t, req, rec)
	return got
}

func checkRoomReads(t *testing.T, s contractServer, actor string, want apigen.Room) {
	t.Helper()
	got := roomResponse(t, s, viewRoom(actor, want.Id.String()), 200)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("view = %+v, want %+v", got, want)
	}
	req, rec := s.send(contractRequest{method: "GET", path: "/rooms?propertyId=" + want.PropertyId.String(), actor: actor})
	loadContract(t).validate(t, req, rec)
	var page apigen.RoomList
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 1 ||
		page.Items[0].Id != want.Id || page.Items[0].Status != want.Status ||
		!slices.Equal(page.Items[0].AllowedActions, want.AllowedActions) {
		t.Errorf("list = %d %s, want %s with %v", rec.Code, rec.Body, want.Status, want.AllowedActions)
	}
}

func TestLEASE_024_RoomChangesOnlyStatusAndAudit(t *testing.T) {
	for _, actor := range []struct{ header, id string }{{asStaff, activeID}, {asAdmin, adminID}} {
		for _, tc := range []struct {
			verb, before string
			after        apigen.RoomStatus
			next         string
		}{
			{"deactivate", "rentable", "inactive", "leasing.room.restore"},
			{"restore", "inactive", "rentable", "leasing.room.deactivate"},
		} {
			t.Run(tc.verb+"/"+actor.header, func(t *testing.T) {
				ctx := t.Context()
				tx, s := roomFacilityServer(t)
				var id string
				err := tx.QueryRow(ctx, `INSERT INTO leasing_room
					(property_id, number, type, floor, area_hundredths, notes, status, source_system, legacy_id)
					VALUES ($1, 'A2', 'apartment', '2F', 1250, ' 朝南 ', $2, 'sample', '11') RETURNING id`,
					pendingID, tc.before).Scan(&id)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := tx.Exec(ctx, `INSERT INTO leasing_room_rent
					(room_id, cycle, monthly_rent, billing_half_months, source_system, legacy_id)
					VALUES ($1, 'annual', 8000, 23, 'sample', '12'), ($1, 'monthly', 9000, 2, 'sample', '13')`, id); err != nil {
					t.Fatal(err)
				}
				if _, err := tx.Exec(ctx, `INSERT INTO leasing_room_facility(room_id, facility_id, source_system, legacy_id)
					VALUES ($1, $2, 'sample', '14'), ($1, $3, 'sample', '15')`, id, activeID, inactiveID); err != nil {
					t.Fatal(err)
				}
				if _, err := tx.Exec(ctx, "UPDATE leasing_facility SET status = 'inactive' WHERE id = $1", inactiveID); err != nil {
					t.Fatal(err)
				}
				want := roomResponse(t, s, viewRoom(actor.header, id), 200)
				if string(want.Status) != tc.before || len(want.Rents) != 2 || len(want.Facilities) != 2 {
					t.Fatalf("unexpected initial room: %+v", want)
				}
				want.Status = tc.after
				want.AllowedActions = []string{"leasing.room.update", tc.next}
				if actor.header == asAdmin {
					want.AllowedActions = append(want.AllowedActions, "leasing.room.delete")
				}
				var before int64
				if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
					t.Fatal(err)
				}
				got := roomResponse(t, s, roomCommand(actor.header, id, tc.verb), 200)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s = %+v, want %+v", tc.verb, got, want)
				}
				checkRoomReads(t, s, actor.header, want)
				var preserved bool
				err = tx.QueryRow(ctx, `SELECT source_system = 'sample' AND legacy_id = '11'
					AND (SELECT count(*) FROM leasing_room_rent WHERE room_id = $1 AND source_system = 'sample'
						AND (cycle, legacy_id) IN (('annual','12'), ('monthly','13'))) = 2
					AND (SELECT count(*) FROM leasing_room_facility WHERE room_id = $1 AND source_system = 'sample'
						AND (facility_id, legacy_id) IN (($2::uuid,'14'), ($3::uuid,'15'))) = 2
					FROM leasing_room WHERE id = $1`, id, activeID, inactiveID).Scan(&preserved)
				if err != nil || !preserved {
					t.Errorf("source fields preserved = %t, %v", preserved, err)
				}
				var total, matching int
				err = tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1 AND action = $2
					AND target_type = 'room' AND target_id = $3) FROM platform_audit_log WHERE id > $4`,
					actor.id, "leasing.room."+tc.verb, id, before).Scan(&total, &matching)
				if err != nil || total != 1 || matching != 1 {
					t.Errorf("audits = %d, matching = %d, %v, want one targeting only the room ID", total, matching, err)
				}
			})
		}
	}
}

func TestLEASE_024_UpdateAfterRoomDeactivation(t *testing.T) {
	for _, actor := range []string{asStaff, asAdmin} {
		t.Run(actor, func(t *testing.T) {
			_, s := roomTestServer(t)
			created := roomResponse(t, s, createRoom(actor, "new-room", pendingID, "101", "suite"), 201)
			rentable := []string{"leasing.room.update", "leasing.room.deactivate"}
			if actor == asAdmin {
				rentable = append(rentable, "leasing.room.delete")
			}
			if created.Status != "rentable" || !slices.Equal(created.AllowedActions, rentable) {
				t.Errorf("create = %+v, want rentable with %v", created, rentable)
			}
			checkRoomReads(t, s, actor, created)
			id := created.Id.String()
			first := roomResponse(t, s, updateRoom(actor, id, "102"), 200)
			if first.Id != created.Id || first.Number != "102" || first.Status != "rentable" || !slices.Equal(first.AllowedActions, rentable) {
				t.Errorf("update = %+v, want rentable with %v", first, rentable)
			}
			checkRoomReads(t, s, actor, first)
			disabled := roomResponse(t, s, roomCommand(actor, id, "deactivate"), 200)
			inactive := []string{"leasing.room.update", "leasing.room.restore"}
			if actor == asAdmin {
				inactive = append(inactive, "leasing.room.delete")
			}
			if disabled.Id != created.Id || disabled.Status != "inactive" || !slices.Equal(disabled.AllowedActions, inactive) {
				t.Fatalf("deactivate = %+v, want inactive with %v", disabled, inactive)
			}
			checkRoomReads(t, s, actor, disabled)
			got := roomResponse(t, s, updateRoom(actor, id, "103"), 200)
			if got.Id != created.Id || got.Number != "103" || got.Status != "inactive" || !slices.Equal(got.AllowedActions, inactive) {
				t.Errorf("update after deactivation = %+v, want 103 inactive with %v", got, inactive)
			}
			checkRoomReads(t, s, actor, got)
		})
	}
}

func TestLEASE_014_RoomChangesAfterPropertyEnd(t *testing.T) {
	tx, s := roomTestServer(t)
	id := addRoom(t, tx, inactiveID, "101")
	for _, tc := range []struct {
		verb   string
		status apigen.RoomStatus
		next   string
	}{
		{"deactivate", "inactive", "leasing.room.restore"},
		{"restore", "rentable", "leasing.room.deactivate"},
	} {
		got := roomResponse(t, s, roomCommand(asStaff, id, tc.verb), 200)
		if got.Id.String() != id || got.PropertyId.String() != inactiveID || got.Status != tc.status ||
			!slices.Equal(got.AllowedActions, []string{"leasing.room.update", tc.next}) {
			t.Fatalf("unexpected room after %s: %+v", tc.verb, got)
		}
		checkRoomReads(t, s, asStaff, got)
		var status string
		err := tx.QueryRow(t.Context(), "SELECT status FROM leasing_property WHERE id = $1", inactiveID).Scan(&status)
		if err != nil || status != "ended" {
			t.Fatalf("property after %s = %s, %v, want ended", tc.verb, status, err)
		}
	}
}

func wantRoomStateError(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	p := decodeProblem(t, rec)
	if rec.Code != 409 || p.Status != 409 || p.Code != "leasing.room_state" || p.Title != "房間目前的狀態不允許此操作" {
		t.Fatalf("got %d %s, want 409 leasing.room_state with the state conflict message", rec.Code, rec.Body)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["operationRefused"] != nil {
		t.Errorf("non-idempotent error must omit operationRefused: %s", rec.Body)
	}
}

func TestLEASE_024_RoomCommandErrors(t *testing.T) {
	for _, verb := range []string{"deactivate", "restore"} {
		t.Run(verb+"/conflict", func(t *testing.T) {
			tx, s := roomTestServer(t)
			id := addRoom(t, tx, pendingID, "101")
			if verb == "deactivate" {
				roomResponse(t, s, roomCommand(asStaff, id, verb), 200)
			}
			before := roomResponse(t, s, viewRoom(asStaff, id), 200)
			if slices.Contains(before.AllowedActions, "leasing.room."+verb) {
				t.Errorf("disallowed %s advertised in %v", verb, before.AllowedActions)
			}
			req, rec := s.send(roomCommand(asStaff, id, verb))
			loadContract(t).validate(t, req, rec)
			wantRoomStateError(t, rec)
			checkRoomReads(t, s, asStaff, before)
		})
		t.Run(verb+"/missing", func(t *testing.T) {
			_, s := roomTestServer(t)
			req, rec := s.send(roomCommand(asStaff, unknownID, verb))
			loadContract(t).validate(t, req, rec)
			checkRefusal(t, rec, 404, domain.ErrRoomNotFound, false)
		})
	}
}
