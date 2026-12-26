//go:build integration

package server_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

func roomFacilityServer(t *testing.T) (pgx.Tx, contractServer) {
	t.Helper()
	tx, s := roomTestServer(t)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_facility(id, category, name) VALUES
		($1, 'room', 'A冷氣'), ($2, 'room', 'B衣櫥'), ($3, 'room', 'C書桌'),
		($4, 'public', 'D大廳')`, activeID, inactiveID, adminID, pendingID); err != nil {
		t.Fatal(err)
	}
	return tx, s
}

func wantRoomFacilities(t *testing.T, s contractServer, r contractRequest, want ...propertyFacility) string {
	t.Helper()
	req, rec := s.send(r)
	status := 200
	if r.method == "POST" {
		status = 201
	}
	var got struct {
		ID         string
		Facilities []propertyFacility
	}
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.ID == "" ||
		got.Facilities == nil || !slices.Equal(got.Facilities, want) {
		t.Fatalf("%s %s = %d %s, want %d with facilities %v", r.method, r.path, rec.Code, rec.Body, status, want)
	}
	loadContract(t).validate(t, req, rec)
	if r.method != "POST" && r.path != "/rooms/"+got.ID {
		t.Fatalf("wrong room %s for %s", got.ID, r.path)
	}
	if r.method != "GET" {
		wantRoomFacilities(t, s, viewRoom(r.actor, got.ID), want...)
	}
	return got.ID
}

func TestLEASE_003_RoomFacilityDefaults(t *testing.T) {
	for _, name := range []string{"LEASE-003 omitted", "LEASE-003 empty"} {
		t.Run(name, func(t *testing.T) {
			_, s := roomFacilityServer(t)
			post := createRoom(asStaff, "defaults", pendingID, "101", "suite")
			if name == "LEASE-003 empty" {
				post = withFacilities(t, post)
			}
			id := wantRoomFacilities(t, s, post)
			put := updateRoom(asStaff, id, "101")
			wantRoomFacilities(t, s, withFacilities(t, put, activeID), propertyFacility{activeID, "A冷氣", "active"})
			if name == "LEASE-003 empty" {
				put = withFacilities(t, put)
			}
			wantRoomFacilities(t, s, put)
		})
	}
}

func TestLEASE_003_RoomFacilityReplacement(t *testing.T) {
	ctx := t.Context()
	tx, s := roomFacilityServer(t)
	ac := propertyFacility{activeID, "A冷氣", "active"}
	wardrobe := propertyFacility{inactiveID, "B衣櫥", "active"}
	desk := propertyFacility{adminID, "C書桌", "active"}
	post := createRoom(asStaff, "parking", pendingID, "P1", "parking")
	id := wantRoomFacilities(t, s, withFacilities(t, post, desk.ID, ac.ID, desk.ID), ac, desk)
	if _, err := tx.Exec(ctx, `UPDATE leasing_room_facility SET source_system = 'import', legacy_id = 'A1'
		WHERE room_id = $1 AND facility_id = $2`, id, ac.ID); err != nil {
		t.Fatal(err)
	}
	put := updateRoom(asStaff, id, "101")
	wantRoomFacilities(t, s, withFacilities(t, put, wardrobe.ID, ac.ID, ac.ID), ac, wardrobe)
	var source, legacy string
	err := tx.QueryRow(ctx, `SELECT source_system, legacy_id FROM leasing_room_facility
		WHERE room_id = $1 AND facility_id = $2`, id, ac.ID).Scan(&source, &legacy)
	if err != nil || source != "import" || legacy != "A1" {
		t.Errorf("retained facility source = %q, %q, %v, want import, A1", source, legacy, err)
	}
}

func unavailableRoomFacility(field string) apigen.FieldError {
	return apigen.FieldError{Field: field, Code: "leasing.room_facility_unavailable", Message: "這個設備不能選用，請重新選擇"}
}

func TestLEASE_003_UnavailableRoomFacilities(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ids, fields []string
	}{
		{"LEASE-003 inactive", []string{inactiveID}, []string{"facilityIds[0]"}},
		{"LEASE-003 missing", []string{unknownID}, []string{"facilityIds[0]"}},
		{"LEASE-003 public", []string{pendingID}, []string{"facilityIds[0]"}},
		{"LEASE-003 all errors at original indices", []string{activeID, inactiveID, activeID, unknownID, pendingID, inactiveID},
			[]string{"facilityIds[1]", "facilityIds[3]", "facilityIds[4]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := roomFacilityServer(t)
			setFacilityState(t, s, inactiveID, "deactivate")
			id := addRoom(t, tx, pendingID, "101")
			var want []apigen.FieldError
			for _, field := range tc.fields {
				want = append(want, unavailableRoomFacility(field))
			}
			for _, r := range []contractRequest{
				createRoom(asStaff, "invalid", pendingID, "102", "suite"),
				updateRoom(asStaff, id, "103"),
			} {
				t.Run("LEASE-003 "+r.method, func(t *testing.T) {
					req, rec := s.send(withFacilities(t, r, tc.ids...))
					if len(want) == 1 {
						wantRoomError(t, rec, 422, want[0])
					} else {
						wantPropertyFieldErrors(t, rec, 422, want...)
					}
					loadContract(t).validate(t, req, rec)
				})
			}
			if items := roomList(t, s, "?propertyId="+pendingID).Items; len(items) != 1 || items[0]["number"] != "101" {
				t.Errorf("rejected requests changed rooms: %v", items)
			}
			wantRoomFacilities(t, s, viewRoom(asStaff, id))
		})
	}
}

func TestLEASE_003_InactiveRoomFacility(t *testing.T) {
	_, s := roomFacilityServer(t)
	ac := propertyFacility{activeID, "A冷氣", "active"}
	post := createRoom(asStaff, "initial", pendingID, "101", "suite")
	id := wantRoomFacilities(t, s, withFacilities(t, post, ac.ID), ac)
	setFacilityState(t, s, ac.ID, "deactivate")
	ac.Status = "inactive"
	put := updateRoom(asStaff, id, "102")
	selected := withFacilities(t, put, ac.ID)
	t.Run("LEASE-003 retain after deactivation", func(t *testing.T) {
		wantRoomFacilities(t, s, viewRoom(asStaff, id), ac)
		desk := propertyFacility{adminID, "C書桌", "active"}
		wantRoomFacilities(t, s, withFacilities(t, put, desk.ID, ac.ID), ac, desk)
	})
	t.Run("LEASE-003 another room does not qualify", func(t *testing.T) {
		other := createRoom(asStaff, "other", pendingID, "103", "suite")
		_, rec := s.send(withFacilities(t, other, ac.ID))
		wantRoomError(t, rec, 422, unavailableRoomFacility("facilityIds[0]"))
		otherID := wantRoomFacilities(t, s, createRoom(asStaff, "empty", pendingID, "104", "suite"))
		_, rec = s.send(withFacilities(t, updateRoom(asStaff, otherID, "104"), ac.ID))
		wantRoomError(t, rec, 422, unavailableRoomFacility("facilityIds[0]"))
		wantRoomFacilities(t, s, viewRoom(asStaff, otherID))
	})
	t.Run("LEASE-003 cannot add back after saving removal", func(t *testing.T) {
		wantRoomFacilities(t, s, withFacilities(t, put))
		_, rec := s.send(selected)
		wantRoomError(t, rec, 422, unavailableRoomFacility("facilityIds[0]"))
		wantRoomFacilities(t, s, viewRoom(asStaff, id))
	})
}

func TestLEASE_003_RoomFacilityRollback(t *testing.T) {
	for _, method := range []string{"POST", "PUT"} {
		t.Run("LEASE-003 "+method, func(t *testing.T) {
			ctx := t.Context()
			tx, s := roomFacilityServer(t)
			id := addRoom(t, tx, pendingID, "101")
			if _, err := tx.Exec(ctx, `INSERT INTO leasing_room_facility(room_id, facility_id) VALUES ($1, $2)`, id, activeID); err != nil {
				t.Fatal(err)
			}
			before := roomView(t, s, asStaff, id)
			// Sequence increments survive rollback. Fail only after the second link was inserted.
			if _, err := tx.Exec(ctx, `CREATE TEMP SEQUENCE room_link_attempts;
				CREATE FUNCTION pg_temp.fail_second_link() RETURNS trigger LANGUAGE plpgsql AS $$
				BEGIN
					IF nextval('pg_temp.room_link_attempts') = 2 THEN
						RAISE EXCEPTION 'forced room facility failure';
					END IF;
					RETURN NEW;
				END $$;
				CREATE TRIGGER fail_second_link AFTER INSERT ON leasing_room_facility
				FOR EACH ROW EXECUTE FUNCTION pg_temp.fail_second_link()`); err != nil {
				t.Fatal(err)
			}
			r := createRoom(asStaff, "rollback", pendingID, "102", "suite")
			if method == "PUT" {
				r = updateRoom(asStaff, id, "102")
			}
			_, rec := s.send(withFacilities(t, r, adminID, inactiveID))
			if rec.Code != 500 {
				t.Fatalf("%s = %d %s, want 500", method, rec.Code, rec.Body)
			}
			var attempts, rooms, links int
			err := tx.QueryRow(ctx, `SELECT currval('pg_temp.room_link_attempts'),
				(SELECT count(*) FROM leasing_room WHERE property_id = $1),
				(SELECT count(*) FROM leasing_room_facility)`, pendingID).Scan(&attempts, &rooms, &links)
			if err != nil || attempts != 2 || rooms != 1 || links != 1 {
				t.Errorf("attempts=%d rooms=%d links=%d err=%v, want two attempts and only the original rows", attempts, rooms, links, err)
			}
			if got := roomView(t, s, asStaff, id); !reflect.DeepEqual(got, before) {
				t.Errorf("failed write changed room from %v to %v", before, got)
			}
		})
	}
}
