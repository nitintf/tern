package idempotency

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nitintf/tern/internal/store"
)

// memStore is an in-memory Store that behaves like the Postgres one.
type memStore struct {
	mu   sync.Mutex
	keys map[string]store.IdempotencyRecord
}

func newMemStore() *memStore { return &memStore{keys: map[string]store.IdempotencyRecord{}} }

func (m *memStore) ClaimIdempotencyKey(_ context.Context, key string, hash []byte, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.keys[key]; ok {
		return false, nil
	}
	m.keys[key] = store.IdempotencyRecord{Key: key, RequestHash: hash, CreatedAt: now}
	return true, nil
}

func (m *memStore) GetIdempotencyKey(_ context.Context, key string) (store.IdempotencyRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.keys[key]
	if !ok {
		return store.IdempotencyRecord{}, store.ErrNotFound
	}
	return rec, nil
}

func (m *memStore) SaveIdempotencyResponse(_ context.Context, rec store.IdempotencyRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := m.keys[rec.Key]
	rec.Done, rec.CreatedAt = true, old.CreatedAt
	m.keys[rec.Key] = rec
	return nil
}

func (m *memStore) DeleteIdempotencyKey(_ context.Context, key string, createdAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec, ok := m.keys[key]; ok && rec.CreatedAt.Equal(createdAt) {
		delete(m.keys, key)
	}
	return nil
}

type harness struct {
	handler http.Handler
	store   *memStore
	calls   atomic.Int32
	status  int
	now     time.Time
}

func newHarness() *harness {
	h := &harness{store: newMemStore(), status: http.StatusCreated, now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := h.calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Location", "/links/abc")
		w.WriteHeader(h.status)
		_, _ = w.Write([]byte(`{"call":` + string(rune('0'+n)) + `}`))
	})
	h.handler = Middleware(h.store, func() time.Time { return h.now }, func(r *http.Request) string {
		if u := r.Header.Get(testUserHeader); u != "" {
			return u
		}
		return "u1"
	})(inner)
	return h
}

// testUserHeader sets the scope of a test request. Without it the
// scope is "u1".
const testUserHeader = "X-Test-User"

func (h *harness) post(t *testing.T, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	return h.postAs(t, "", key, body)
}

func (h *harness) postAs(t *testing.T, user, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/links", strings.NewReader(body))
	if key != "" {
		req.Header.Set(Header, key)
	}
	if user != "" {
		req.Header.Set(testUserHeader, user)
	}
	rr := httptest.NewRecorder()
	h.handler.ServeHTTP(rr, req)
	return rr
}

func TestRetryReplaysTheFirstResponse(t *testing.T) {
	h := newHarness()
	first := h.post(t, "k1", `{"url":"https://example.com"}`)
	retry := h.post(t, "k1", `{"url":"https://example.com"}`)

	if h.calls.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", h.calls.Load())
	}
	if retry.Code != first.Code || retry.Body.String() != first.Body.String() ||
		retry.Header().Get("Location") != "/links/abc" || retry.Header().Get("Content-Type") != "application/json" {
		t.Errorf("retry = %d %s %v, want the first response", retry.Code, retry.Body, retry.Header())
	}
	if first.Header().Get(ReplayedHeader) != "" || retry.Header().Get(ReplayedHeader) != "true" {
		t.Errorf("Idempotent-Replayed: first %q, retry %q", first.Header().Get(ReplayedHeader), retry.Header().Get(ReplayedHeader))
	}
}

func TestNoKeyRunsEveryTime(t *testing.T) {
	h := newHarness()
	h.post(t, "", `{}`)
	h.post(t, "", `{}`)
	if h.calls.Load() != 2 {
		t.Errorf("handler ran %d times, want 2", h.calls.Load())
	}
}

func TestSameKeyDifferentBodyIsRefused(t *testing.T) {
	h := newHarness()
	h.post(t, "k1", `{"url":"https://example.com/a"}`)
	rr := h.post(t, "k1", `{"url":"https://example.com/b"}`)
	if rr.Code != http.StatusUnprocessableEntity || !strings.Contains(rr.Body.String(), "idempotency_key_reused") {
		t.Errorf("status = %d, body %s, want 422 idempotency_key_reused", rr.Code, rr.Body)
	}
}

func TestInProgressKeyAnswers409(t *testing.T) {
	h := newHarness()
	// A claimed key with no response yet: the first request is running.
	h.store.keys["u1:k1"] = store.IdempotencyRecord{Key: "u1:k1", RequestHash: mustHash(t, `{}`), CreatedAt: h.now}
	rr := h.post(t, "k1", `{}`)
	if rr.Code != http.StatusConflict || rr.Header().Get("Retry-After") == "" {
		t.Errorf("status = %d, headers %v, want 409 with Retry-After", rr.Code, rr.Header())
	}
}

func TestAbandonedKeyIsTakenOver(t *testing.T) {
	h := newHarness()
	h.store.keys["u1:k1"] = store.IdempotencyRecord{Key: "u1:k1", RequestHash: mustHash(t, `{}`), CreatedAt: h.now.Add(-2 * abandonAfter)}
	if rr := h.post(t, "k1", `{}`); rr.Code != http.StatusCreated || h.calls.Load() != 1 {
		t.Errorf("status = %d, calls %d, want the request to run", rr.Code, h.calls.Load())
	}
}

func TestExpiredKeyRunsAgain(t *testing.T) {
	h := newHarness()
	h.post(t, "k1", `{}`)
	h.now = h.now.Add(TTL + time.Minute)
	h.post(t, "k1", `{}`)
	if h.calls.Load() != 2 {
		t.Errorf("handler ran %d times, want 2 after the key expired", h.calls.Load())
	}
}

func TestServerErrorReleasesTheKey(t *testing.T) {
	h := newHarness()
	h.status = http.StatusInternalServerError
	h.post(t, "k1", `{}`)
	h.status = http.StatusCreated
	if rr := h.post(t, "k1", `{}`); rr.Code != http.StatusCreated || h.calls.Load() != 2 {
		t.Errorf("retry after a 500: status %d, calls %d, want it to run again", rr.Code, h.calls.Load())
	}
}

func TestClientErrorIsStored(t *testing.T) {
	h := newHarness()
	h.status = http.StatusConflict
	h.post(t, "k1", `{}`)
	if rr := h.post(t, "k1", `{}`); rr.Code != http.StatusConflict || h.calls.Load() != 1 {
		t.Errorf("retry after a 409: status %d, calls %d, want the stored 409", rr.Code, h.calls.Load())
	}
}

func TestKeyTooLong(t *testing.T) {
	h := newHarness()
	if rr := h.post(t, strings.Repeat("k", 256), `{}`); rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestConcurrentDuplicatesRunOnce(t *testing.T) {
	h := newHarness()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { h.post(t, "k1", `{}`) })
	}
	wg.Wait()
	if h.calls.Load() != 1 {
		t.Errorf("handler ran %d times for 20 concurrent duplicates, want 1", h.calls.Load())
	}
}

func mustHash(t *testing.T, body string) []byte {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/links", strings.NewReader(body))
	hash, err := hashRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func TestKeysAreScopedPerUser(t *testing.T) {
	h := newHarness()
	h.postAs(t, "u1", "k1", `{"url":"https://example.com/private"}`)
	// User 2 picks the same key: their request runs, and they never see
	// user 1's stored response.
	rr := h.postAs(t, "u2", "k1", `{"url":"https://example.com/other"}`)
	if rr.Header().Get(ReplayedHeader) != "" || h.calls.Load() != 2 {
		t.Errorf("second user's request was replayed (calls = %d), want it to run", h.calls.Load())
	}
}
