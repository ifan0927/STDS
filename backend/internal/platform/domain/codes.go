package domain

// Platform-wide codes. Besides the platform module's own rules, these cover
// failures raised by the application and API layers for every module.
var (
	ErrForbidden             = Define("platform.forbidden", KindForbidden, "您沒有執行此操作的權限")
	ErrUnauthenticated       = Define("platform.unauthenticated", KindUnauthenticated, "請先登入")
	ErrInvalidRequest        = Define("platform.invalid_request", KindInvalid, "請求內容格式不正確")
	ErrRouteNotFound         = Define("platform.route_not_found", KindNotFound, "找不到此路徑")
	ErrIdempotencyKeyReused  = Define("platform.idempotency_key_reused", KindInvalid, "此 Idempotency-Key 已用於另一個不同的請求")
	ErrIdempotencyInProgress = Define("platform.idempotency_in_progress", KindConflict, "相同的請求正在處理中，請稍後再試")
	ErrIdempotencyKeyRefused = Define("platform.idempotency_key_refused", KindConflict, "這次送出已被拒絕，請重新送出")
	ErrUserChanged           = Define("platform.user_changed", KindConflict, "登入帳號已變更，請重新整理頁面後再操作")
	ErrInternal              = Define("platform.internal", KindInternal, "系統發生錯誤，請稍後再試")
)
