package domain_test

import (
	"strings"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_017_NewRoomNumber(t *testing.T) {
	longest := "Ab　" + strings.Repeat("房", 17)
	for _, number := range []string{"A 1", longest, "\tB\t"} {
		got, err := domain.ValidateNewRoom(" 　"+number+"　 ", domain.Suite)
		if err != nil || got != number {
			t.Errorf("trimmed number = %q, %v, want %q", got, err, number)
		}
	}
	for _, tc := range []struct{ input, code, message string }{
		{"", "leasing.room_number_required", "請輸入房號"},
		{" 　 ", "leasing.room_number_required", "請輸入房號"},
		{"A\x001", "leasing.room_number_invalid", "房號含有無法使用的字元"},
		{"　" + longest + "甲 ", "leasing.room_number_too_long", "房號最多 20 個字"},
	} {
		_, err := domain.ValidateNewRoom(tc.input, domain.Suite)
		errs := platform.AsErrors(err)
		if len(errs) != 1 || errs[0].Field != "number" || errs[0].Code.ID() != tc.code ||
			errs[0].Code.Kind() != platform.KindInvalid || errs[0].Code.Message() != tc.message {
			t.Errorf("number %q: got %v, want %s on number (%s)", tc.input, err, tc.code, tc.message)
		}
	}
}

func TestLEASE_018_NewRoomType(t *testing.T) {
	for _, kind := range []domain.RoomType{"suite", "shared", "apartment", "house", "parking"} {
		if _, err := domain.ValidateNewRoom("101", kind); err != nil {
			t.Errorf("type %q: %v", kind, err)
		}
	}
	for _, kind := range []domain.RoomType{"", "studio", "Suite"} {
		_, err := domain.ValidateNewRoom("101", kind)
		errs := platform.AsErrors(err)
		if len(errs) != 1 || errs[0].Field != "type" || errs[0].Code != platform.ErrInvalidRequest {
			t.Errorf("type %q: got %v, want platform.invalid_request on type", kind, err)
		}
	}
}
