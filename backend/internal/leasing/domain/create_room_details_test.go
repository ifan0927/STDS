package domain_test

import (
	"math"
	"strings"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_019_RoomFloor(t *testing.T) {
	longest := "A 　" + strings.Repeat("𠮷", 7)
	for _, floor := range []string{"", "B1", "地下室", "2F", longest} {
		got, err := domain.ValidateRoomFloor(" 　" + floor + "　 ")
		if err != nil || got != floor {
			t.Errorf("trimmed floor = %q, %v, want %q", got, err, floor)
		}
	}
	for _, tc := range []struct{ input, code, message string }{
		{"B\x001", "leasing.room_floor_invalid", "樓層含有無法使用的字元"},
		{"　" + longest + "甲 ", "leasing.room_floor_too_long", "樓層最多 10 個字"},
	} {
		_, err := domain.ValidateRoomFloor(tc.input)
		wantRoomFieldError(t, err, "floor", tc.code, tc.message)
	}
}

func TestLEASE_019_RoomAreaHundredths(t *testing.T) {
	// The database upper bound belongs to the contract only.
	for _, area := range []int{1, 1250, math.MaxInt32 + 1} {
		if err := domain.ValidateRoomAreaHundredths(area); err != nil {
			t.Errorf("areaHundredths %d: %v", area, err)
		}
	}
	for _, area := range []int{0, -1} {
		err := domain.ValidateRoomAreaHundredths(area)
		wantRoomFieldError(t, err, "areaHundredths", "leasing.room_area_not_positive", "坪數要大於 0")
	}
}

func TestLEASE_022_RoomNote(t *testing.T) {
	longest := " \n" + strings.Repeat("🏠", 1996) + "\n　"
	for _, tc := range []struct{ input, want string }{
		{"", ""}, {" \t　\n ", ""}, {"\n\n", ""}, {longest, longest},
	} {
		got, err := domain.ValidateRoomNote(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("note = %q, %v, want %q", got, err, tc.want)
		}
	}
	for _, tc := range []struct{ input, code, message string }{
		{"甲\x00乙", "leasing.room_note_invalid", "備註含有無法使用的字元"},
		{longest + " ", "leasing.room_note_too_long", "備註最多 2,000 個字"},
	} {
		_, err := domain.ValidateRoomNote(tc.input)
		wantRoomFieldError(t, err, "note", tc.code, tc.message)
	}
}

func wantRoomFieldError(t *testing.T, err *platform.Error, field, code, message string) {
	t.Helper()
	if err == nil || err.Field != field || err.Code.ID() != code ||
		err.Code.Kind() != platform.KindInvalid || err.Code.Message() != message {
		t.Errorf("got %v, want %s on %s (%s)", err, code, field, message)
	}
}
