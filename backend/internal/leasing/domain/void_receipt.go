package domain

import (
	"strings"
	"unicode/utf8"

	platform "stds/backend/internal/platform/domain"
)

var (
	ErrReceiptNotFound      = platform.Define("leasing.receipt_not_found", platform.KindNotFound, "找不到此收款紀錄")
	ErrReceiptAlreadyVoided = platform.Define("leasing.receipt_already_voided", platform.KindConflict, "此筆收款已作廢")
	ErrVoidReasonRequired   = platform.Define("leasing.void_reason_required", platform.KindInvalid, "請填寫作廢原因")
	ErrVoidReasonTooLong    = platform.Define("leasing.void_reason_too_long", platform.KindInvalid, "作廢原因最多 200 個字")
)

func ValidateVoidReason(raw string) (string, *platform.Error) {
	reason := strings.TrimSpace(raw)
	switch {
	case reason == "":
		return "", platform.AtField(ErrVoidReasonRequired, "reason")
	case strings.ContainsRune(reason, '\x00'):
		return "", platform.AtField(platform.ErrInvalidRequest, "reason")
	case utf8.RuneCountInString(reason) > 200:
		return "", platform.AtField(ErrVoidReasonTooLong, "reason")
	}
	return reason, nil
}

func ValidateReceiptVoid(voided bool, reason string) (string, *platform.Error) {
	if voided {
		return "", platform.New(ErrReceiptAlreadyVoided)
	}
	return ValidateVoidReason(reason)
}
