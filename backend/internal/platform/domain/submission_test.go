package domain_test

import (
	"testing"

	"stds/backend/internal/platform/domain"
)

func TestSubmissionConflicts(t *testing.T) {
	for _, tc := range []struct {
		code        domain.Code
		id, message string
	}{
		{domain.ErrIdempotencyKeyRefused, "platform.idempotency_key_refused", "這次送出已被拒絕，請重新送出"},
		{domain.ErrUserChanged, "platform.user_changed", "登入帳號已變更，請重新整理頁面後再操作"},
	} {
		if tc.code.ID() != tc.id || tc.code.Message() != tc.message || tc.code.Kind() != domain.KindConflict {
			t.Errorf("want conflict %s %q, got %v", tc.id, tc.message, tc.code)
		}
	}
}
