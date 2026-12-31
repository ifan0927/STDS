package domain_test

import (
	"strings"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_041_VoidReason(t *testing.T) {
	limit := strings.Repeat("錯", 200)
	for _, tc := range []struct{ name, raw, want, code, message string }{
		{"LEASE-041 blank", " 　\t\n", "", "leasing.void_reason_required", "請填寫作廢原因"},
		{"LEASE-041 too long", limit + "字", "", "leasing.void_reason_too_long", "作廢原因最多 200 個字"},
		{"LEASE-041 trimmed limit", "　 " + limit + " 　", limit, "", ""},
		{"LEASE-041 interior spaces", " 甲　 乙 ", "甲　 乙", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.ValidateVoidReason(tc.raw)
			if tc.code == "" {
				if err != nil || got != tc.want {
					t.Errorf("reason = %q, %v, want %q", got, err, tc.want)
				}
				return
			}
			if err == nil || err.Code.Kind() != platform.KindInvalid || err.Code.ID() != tc.code ||
				err.Code.Message() != tc.message || err.Field != "reason" {
				t.Errorf("got %v, want %s (%s) at reason", err, tc.code, tc.message)
			}
		})
	}
}
