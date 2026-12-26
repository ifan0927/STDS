//go:build integration

package server_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_019_CreateRoomEmptyDetails(t *testing.T) {
	tx, s := roomTestServer(t)
	c := loadContract(t)
	for _, tc := range []struct {
		name, number string
		details      map[string]any
	}{
		{"LEASE-019 omitted", "101", nil},
		{"LEASE-022 empty strings", "102", map[string]any{"floor": "", "note": ""}},
		{"LEASE-022 whitespace", "103", map[string]any{"floor": " 　", "note": " \n　\t "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(roomWithDetails(t, pendingID, tc.number, tc.details))
			c.validate(t, req, rec)
			var got map[string]any
			if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
				t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
			}
			if _, present := got["areaHundredths"]; present || got["floor"] != "" || got["note"] != "" {
				t.Errorf("want empty floor and note and no areaHundredths, got %s", rec.Body)
			}
			var floor, area, note bool
			err := tx.QueryRow(t.Context(), `SELECT floor IS NULL, area_hundredths IS NULL, notes IS NULL
				FROM leasing_room WHERE id = $1`, got["id"]).Scan(&floor, &area, &note)
			if err != nil || !floor || !area || !note {
				t.Errorf("NULL floor, area, notes = %t, %t, %t, %v, want all NULL", floor, area, note, err)
			}
		})
	}
}

func TestLEASE_022_CreateRoomStoredDetails(t *testing.T) {
	tx, s := roomTestServer(t)
	c := loadContract(t)
	for _, tc := range []struct {
		name, number, floor, note string
		area                      int
	}{
		{"LEASE-019 basement", "101", "B1", " 第一行\n第二行　", 1},
		{"LEASE-019 maximum area", "102", "地下室", "甲", math.MaxInt32},
		{"LEASE-022 longest note", "103", "2F", strings.Repeat("🏠", 2000), 1250},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(roomWithDetails(t, pendingID, tc.number, map[string]any{
				"floor": " 　" + tc.floor + "　 ", "areaHundredths": tc.area, "note": tc.note,
			}))
			c.validate(t, req, rec)
			var got apigen.Room
			if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
				t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
			}
			if got.Floor != tc.floor || got.AreaHundredths == nil || *got.AreaHundredths != tc.area || got.Note != tc.note {
				t.Errorf("unexpected room details: %s", rec.Body)
			}
			var floor, note string
			var area int
			err := tx.QueryRow(t.Context(), `SELECT floor, area_hundredths, notes FROM leasing_room WHERE id = $1`,
				got.Id.String()).Scan(&floor, &area, &note)
			if err != nil || floor != tc.floor || area != tc.area || note != tc.note {
				t.Errorf("stored floor, area, notes = %q, %d, %q, %v", floor, area, note, err)
			}
		})
	}
}

func TestLEASE_019_CreateRoomDetailsBeforeLookups(t *testing.T) {
	// Room 101 already exists on activeID. Even a discarded lookup is premature.
	s, trace := tracePropertyRooms(t)
	for _, tc := range []struct {
		name, property string
		want           apigen.FieldError
	}{
		{"LEASE-019 floor before duplicate", activeID, apigen.FieldError{
			Field: "floor", Code: "leasing.room_floor_invalid", Message: "樓層含有無法使用的字元",
		}},
		{"LEASE-022 note before property", unknownID, apigen.FieldError{
			Field: "note", Code: "leasing.room_note_invalid", Message: "備註含有無法使用的字元",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace.statements = nil
			_, rec := s.send(roomWithDetails(t, tc.property, "101", map[string]any{tc.want.Field: "甲\x00乙"}))
			wantRoomError(t, rec, 422, tc.want)
			if len(trace.statements) != 0 {
				t.Errorf("unexpected property or room SQL: %v", trace.statements)
			}
		})
	}
}
