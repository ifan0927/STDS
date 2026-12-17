package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"time"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/domain"
)

// IdempotencyHeader is the request header carrying the client's key.
const IdempotencyHeader = "Idempotency-Key"

// Idempotency replays the saved response when a client resends a request
// with the same Idempotency-Key. Requests without the header pass through.
// A key reused for a different request is rejected, as is a resend while the
// first request is still running. Server errors are not saved, so the
// client may retry them with the same key.
func Idempotency(store application.IdempotencyStore, clock func() time.Time) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(IdempotencyHeader)
			if key == "" || r.Method == http.MethodGet || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			actor, err := ActorFrom(r.Context())
			if err != nil {
				WriteProblem(w, r, err)
				return
			}
			if len(key) > 200 {
				WriteProblem(w, r, domain.AtField(domain.ErrInvalidRequest, IdempotencyHeader))
				return
			}

			body, err := io.ReadAll(r.Body)
			if err != nil {
				WriteProblem(w, r, domain.New(domain.ErrInvalidRequest))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			hash := requestHash(r, body)

			existing, claimed, err := store.Claim(r.Context(), actor.UserID, key, hash, clock().UTC())
			if err != nil {
				WriteProblem(w, r, err)
				return
			}
			if !claimed {
				switch {
				case existing.RequestHash != hash:
					WriteProblem(w, r, domain.New(domain.ErrIdempotencyKeyReused))
				case existing.Response == nil:
					WriteProblem(w, r, domain.New(domain.ErrIdempotencyInProgress))
				default:
					w.Header().Set("Content-Type", existing.Response.ContentType)
					w.Header().Set("Idempotent-Replayed", "true")
					w.WriteHeader(existing.Response.Status)
					_, _ = w.Write(existing.Response.Body)
				}
				return
			}

			rec := &capture{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			// Use a context that survives client disconnects so the key is
			// never left in progress.
			ctx := context.WithoutCancel(r.Context())
			if rec.status >= 500 {
				_ = store.Release(ctx, actor.UserID, key)
				return
			}
			_ = store.Complete(ctx, actor.UserID, key, application.StoredResponse{
				Status:      rec.status,
				ContentType: rec.Header().Get("Content-Type"),
				Body:        rec.body.Bytes(),
			})
		})
	}
}

func requestHash(r *http.Request, body []byte) string {
	h := sha256.New()
	_, _ = io.WriteString(h, r.Method+" "+r.URL.RequestURI()+"\n")
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

type capture struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (c *capture) WriteHeader(code int) {
	c.status = code
	c.ResponseWriter.WriteHeader(code)
}

func (c *capture) Write(b []byte) (int, error) {
	c.body.Write(b)
	return c.ResponseWriter.Write(b)
}
