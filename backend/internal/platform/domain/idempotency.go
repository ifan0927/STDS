package domain

import "time"

// IdempotencyRetention is how long the result of a request sent with an
// idempotency key is kept for resends (docs/adr/0026).
const IdempotencyRetention = 24 * time.Hour

// IdempotencyCutoff returns the time before which results saved are past
// their retention at now. One saved exactly at the cutoff is still kept.
func IdempotencyCutoff(now time.Time) time.Time { return now.Add(-IdempotencyRetention) }
