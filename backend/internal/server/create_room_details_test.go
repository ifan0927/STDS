package server_test

import (
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

func roomWithDetails(t *testing.T, propertyID, number string, details map[string]any) contractRequest {
	t.Helper()
	body := map[string]any{"propertyId": propertyID, "number": number, "type": "suite", "hasMeter": true, "rents": json.RawMessage(oneRoomRent)}
	maps.Copy(body, details)
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return contractRequest{method: "POST", path: "/rooms", actor: asStaff, idempotencyKey: t.Name(), body: string(data)}
}

func TestLEASE_019_CreateRoomDetailErrors(t *testing.T) {
	const invalid = "platform.invalid_request"
	c := loadContract(t)
	for _, tc := range []struct {
		name, field string
		value       any
		code        string
	}{
		{"LEASE-019 long floor", "floor", " 　" + strings.Repeat("樓", 11) + "　 ", invalid},
		{"LEASE-019 zero area", "areaHundredths", 0, invalid},
		{"LEASE-019 negative area", "areaHundredths", -1, invalid},
		{"LEASE-019 area overflow", "areaHundredths", math.MaxInt32 + 1, invalid},
		{"LEASE-019 invalid floor", "floor", "B\x001", "leasing.room_floor_invalid"},
		{"LEASE-022 invalid note", "note", "甲\x00乙", "leasing.room_note_invalid"},
		{"LEASE-022 note 2001", "note", strings.Repeat("字", 2001), "leasing.room_note_too_long"},
		{"LEASE-022 note 4000", "note", strings.Repeat("字", 4000), "leasing.room_note_too_long"},
		{"LEASE-022 note 4001", "note", strings.Repeat("字", 4001), invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newContractServer(t)
			req, rec := s.send(roomWithDetails(t, pendingID, "101", map[string]any{tc.field: tc.value}))
			c.validate(t, req, rec)
			if rec.Code != 422 {
				t.Fatalf("got %d %s, want 422", rec.Code, rec.Body)
			}
			p := decodeProblem(t, rec)
			if p.Code != tc.code || p.Errors == nil || len(*p.Errors) != 1 ||
				(*p.Errors)[0].Field != tc.field || (*p.Errors)[0].Code != tc.code {
				t.Errorf("got %s, want %s on %s", rec.Body, tc.code, tc.field)
			}
		})
	}
}

func TestLEASE_022_CreateRoomAllFieldErrors(t *testing.T) {
	s := newContractServer(t)
	req, rec := s.send(roomWithDetails(t, unknownID, " 　 ", map[string]any{
		"floor": "B\x001", "note": "甲\x00乙",
	}))
	loadContract(t).validate(t, req, rec)
	if rec.Code != 422 {
		t.Fatalf("got %d %s, want 422", rec.Code, rec.Body)
	}
	want := []apigen.FieldError{
		{Field: "number", Code: "leasing.room_number_required", Message: "請輸入房號"},
		{Field: "floor", Code: "leasing.room_floor_invalid", Message: "樓層含有無法使用的字元"},
		{Field: "note", Code: "leasing.room_note_invalid", Message: "備註含有無法使用的字元"},
	}
	p := decodeProblem(t, rec)
	if p.Errors == nil || len(*p.Errors) != len(want) {
		t.Fatalf("got %s, want all three field errors", rec.Body)
	}
	for _, e := range want {
		if !slices.Contains(*p.Errors, e) {
			t.Errorf("missing %v in %s", e, rec.Body)
		}
	}
}
