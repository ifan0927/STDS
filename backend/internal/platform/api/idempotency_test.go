package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"stds/backend/internal/platform/api"
	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
)

type memStore struct {
	mu   sync.Mutex
	recs map[string]application.IdempotencyRecord
}

func newMemStore() *memStore { return &memStore{recs: map[string]application.IdempotencyRecord{}} }

func (m *memStore) Claim(_ context.Context, actor, key, hash string, _ time.Time) (application.IdempotencyRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.recs[actor+"/"+key]; ok {
		return r, false, nil
	}
	m.recs[actor+"/"+key] = application.IdempotencyRecord{RequestHash: hash}
	return application.IdempotencyRecord{}, true, nil
}

func (m *memStore) Complete(_ context.Context, actor, key string, resp application.StoredResponse) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.recs[actor+"/"+key]
	r.Response = &resp
	m.recs[actor+"/"+key] = r
	return nil
}

func (m *memStore) Release(_ context.Context, actor, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.recs, actor+"/"+key)
	return nil
}

// counter is a handler that answers with how many times it ran.
type counter struct {
	runs    int
	status  int
	block   chan struct{} // when set, the handler waits on it
	started chan struct{} // when set, closed as the handler starts
}

func (c *counter) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	c.runs++
	if c.started != nil {
		close(c.started)
	}
	if c.block != nil {
		<-c.block
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c.status)
	_, _ = w.Write([]byte(`{"run":` + string(rune('0'+c.runs)) + `}`))
}

func send(h http.Handler, key, body, actorID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/things", strings.NewReader(body))
	if key != "" {
		req.Header.Set(api.IdempotencyHeader, key)
	}
	if actorID != "" {
		req = req.WithContext(api.WithActor(req.Context(), usecase.Actor{UserID: actorID}))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func middleware(store application.IdempotencyStore, next http.Handler) http.Handler {
	return api.Idempotency(store, time.Now)(next)
}

func TestIdempotencyReplaysSameRequest(t *testing.T) {
	c := &counter{status: http.StatusCreated}
	h := middleware(newMemStore(), c)

	first := send(h, "k1", `{"a":1}`, "u1")
	second := send(h, "k1", `{"a":1}`, "u1")

	if c.runs != 1 {
		t.Errorf("handler ran %d times, want 1", c.runs)
	}
	if second.Code != first.Code || second.Body.String() != first.Body.String() {
		t.Errorf("replay = %d %s, want %d %s", second.Code, second.Body, first.Code, first.Body)
	}
	if second.Header().Get("Idempotent-Replayed") != "true" {
		t.Error("replay lacks Idempotent-Replayed header")
	}
}

func TestIdempotencyRejectsKeyReuseForDifferentRequest(t *testing.T) {
	c := &counter{status: http.StatusCreated}
	h := middleware(newMemStore(), c)

	send(h, "k1", `{"a":1}`, "u1")
	rec := send(h, "k1", `{"a":2}`, "u1")

	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "platform.idempotency_key_reused") {
		t.Errorf("got %d %s, want 422 platform.idempotency_key_reused", rec.Code, rec.Body)
	}
	if c.runs != 1 {
		t.Errorf("handler ran %d times, want 1", c.runs)
	}
}

func TestIdempotencyRejectsResendWhileInProgress(t *testing.T) {
	c := &counter{status: http.StatusCreated, block: make(chan struct{}), started: make(chan struct{})}
	h := middleware(newMemStore(), c)

	done := make(chan struct{})
	go func() { send(h, "k1", `{}`, "u1"); close(done) }()
	<-c.started // the first request now holds the key
	rec := send(h, "k1", `{}`, "u1")
	close(c.block)
	<-done

	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "platform.idempotency_in_progress") {
		t.Errorf("got %d %s, want 409 platform.idempotency_in_progress", rec.Code, rec.Body)
	}
}

func TestIdempotencyLetsServerErrorsRetry(t *testing.T) {
	c := &counter{status: http.StatusInternalServerError}
	h := middleware(newMemStore(), c)

	send(h, "k1", `{}`, "u1")
	c.status = http.StatusCreated
	rec := send(h, "k1", `{}`, "u1")

	if c.runs != 2 || rec.Code != http.StatusCreated {
		t.Errorf("runs = %d, status = %d; want 2 runs and 201", c.runs, rec.Code)
	}
}

func TestIdempotencyKeysArePerActor(t *testing.T) {
	c := &counter{status: http.StatusCreated}
	h := middleware(newMemStore(), c)

	send(h, "k1", `{}`, "u1")
	send(h, "k1", `{}`, "u2")

	if c.runs != 2 {
		t.Errorf("handler ran %d times, want 2 (one per actor)", c.runs)
	}
}

func TestIdempotencyWithoutKeyPassesThrough(t *testing.T) {
	c := &counter{status: http.StatusCreated}
	h := middleware(newMemStore(), c)

	send(h, "", `{}`, "u1")
	send(h, "", `{}`, "u1")

	if c.runs != 2 {
		t.Errorf("handler ran %d times, want 2", c.runs)
	}
}

func TestIdempotencyRequiresLogin(t *testing.T) {
	c := &counter{status: http.StatusCreated}
	rec := send(middleware(newMemStore(), c), "k1", `{}`, "")

	if rec.Code != http.StatusUnauthorized || c.runs != 0 {
		t.Errorf("got %d with %d runs, want 401 and no run", rec.Code, c.runs)
	}
}
