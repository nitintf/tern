package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	gocmp "github.com/google/go-cmp/cmp"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/logging"
	"github.com/nitintf/tern/internal/shortcode"
	"github.com/nitintf/tern/internal/store"
)

var testNow = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

// fakeStore keeps links in a map and behaves like the Postgres store.
type fakeStore struct {
	mu      sync.Mutex
	links   map[string]link.Link
	failing error // returned by every call when set
}

func newFakeStore() *fakeStore { return &fakeStore{links: map[string]link.Link{}} }

func (f *fakeStore) CreateLink(_ context.Context, l link.Link) (link.Link, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing != nil {
		return link.Link{}, f.failing
	}
	if _, ok := f.links[l.Code]; ok {
		return link.Link{}, store.ErrCodeTaken
	}
	f.links[l.Code] = l
	return l, nil
}

func (f *fakeStore) GetLinkByCode(_ context.Context, code string) (link.Link, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing != nil {
		return link.Link{}, f.failing
	}
	l, ok := f.links[code]
	if !ok {
		return link.Link{}, store.ErrNotFound
	}
	return l, nil
}

func (f *fakeStore) DisableLink(_ context.Context, code string, ownerID int64, now time.Time) (link.Link, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.links[code]
	if !ok || l.OwnerID != ownerID {
		return link.Link{}, store.ErrNotFound
	}
	l.Disable(now, link.ReasonOwner)
	f.links[code] = l
	return l, nil
}

func (f *fakeStore) ListLinks(_ context.Context, ownerID int64, after *store.LinkCursor, limit int) ([]link.Link, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []link.Link
	for _, l := range f.links {
		if l.OwnerID != ownerID {
			continue
		}
		if after != nil && !olderThan(l, *after) {
			continue
		}
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b link.Link) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// olderThan reports whether l sorts after the cursor, newest first.
func olderThan(l link.Link, c store.LinkCursor) bool {
	if l.CreatedAt.Equal(c.CreatedAt) {
		return l.ID < c.ID
	}
	return l.CreatedAt.Before(c.CreatedAt)
}

func (f *fakeStore) Ping(context.Context) error { return f.failing }

type counterIDs struct {
	mu   sync.Mutex
	next uint64
	err  error
}

func (c *counterIDs) Next(context.Context) (uint64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return 0, c.err
	}
	c.next++
	return c.next, nil
}

type testServer struct {
	handler http.Handler
	store   *fakeStore
	ids     *counterIDs
	stats   *fakeStats
	safety  *fakeChecker
	logs    *bytes.Buffer
}

// fakeChecker stands in for Safe Browsing: it lists the URLs in unsafe,
// or fails with err.
type fakeChecker struct {
	mu     sync.Mutex
	unsafe map[string]link.Reason
	err    error
}

func (c *fakeChecker) Check(_ context.Context, urls []string) (map[string]link.Reason, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return nil, c.err
	}
	out := map[string]link.Reason{}
	for _, u := range urls {
		if r, ok := c.unsafe[u]; ok {
			out[u] = r
		}
	}
	return out, nil
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	public, _ := url.Parse("https://tern.example")
	st, ids, stats, checker := newFakeStore(), &counterIDs{}, &fakeStats{}, &fakeChecker{}
	logs := &bytes.Buffer{}
	logger := logging.New(logs, true, slog.LevelDebug)
	h := New(Deps{
		Store:     st,
		IDs:       ids,
		Codes:     shortcode.New([4]uint32{0x5bd1e995, 0x1b873593, 0xcc9e2d51, 0x85ebca6b}),
		PublicURL: public,
		Log:       logger,
		Sessions:  fakeSessions,
		Stats:     stats,
		Safety:    checker,
		Now:       func() time.Time { return testNow },
	})
	r := httpx.NewRouter(logger, httpx.RouterOptions{JSONLogs: true, Timeout: time.Second, MaxInFlight: 10})
	h.Mount(r)
	return &testServer{handler: r, store: st, ids: ids, stats: stats, safety: checker, logs: logs}
}

// testUserHeader names the user a test request is from. fakeSessions
// reads it in place of a session cookie.
const testUserHeader = "X-Test-User"

// fakeSessions logs the request in as the user in testUserHeader.
func fakeSessions(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.Header.Get(testUserHeader), 10, 64)
		if err == nil && id > 0 {
			r = r.WithContext(auth.WithUser(r.Context(), auth.User{ID: id}))
		}
		next.ServeHTTP(w, r)
	})
}

// do sends a request as user 1.
func (s *testServer) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return s.doAs(t, 1, method, path, body)
}

// doAs sends a request as user userID; 0 sends it logged out.
func (s *testServer) doAs(t *testing.T, userID int64, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID > 0 {
		req.Header.Set(testUserHeader, strconv.FormatInt(userID, 10))
	}
	rr := httptest.NewRecorder()
	s.handler.ServeHTTP(rr, req)
	return rr
}

func decode[T any](t *testing.T, rr *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rr.Body.Bytes(), &v); err != nil {
		t.Fatalf("response is not JSON: %q", rr.Body.String())
	}
	return v
}

func TestCreateLinkGenerated(t *testing.T) {
	s := newTestServer(t)
	rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.com/a?token=secret"}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rr.Code, rr.Body)
	}
	got := decode[linkResponse](t, rr)
	if len(got.Code) != shortcode.Length {
		t.Fatalf("code = %q, want a generated %d-character code", got.Code, shortcode.Length)
	}
	want := linkResponse{
		Code:      got.Code, // generated, checked above
		ShortURL:  "https://tern.example/" + got.Code,
		URL:       "https://example.com/a?token=secret",
		Status:    "active",
		CreatedAt: testNow,
	}
	if diff := gocmp.Diff(want, got); diff != "" {
		t.Errorf("response mismatch (-want +got):\n%s", diff)
	}
	if loc := rr.Header().Get("Location"); loc != "/links/"+got.Code {
		t.Errorf("Location = %q", loc)
	}
	var line map[string]any
	if err := json.Unmarshal(s.logs.Bytes(), &line); err != nil {
		t.Fatalf("want one JSON log line: %s", s.logs)
	}
	if line["link.code"] != got.Code || line["link.host"] != "example.com" ||
		line["request_id"] != rr.Header().Get(middleware.RequestIDHeader) {
		t.Errorf("log line = %v", line)
	}
	if strings.Contains(s.logs.String(), "secret") {
		t.Errorf("destination query string leaked into logs: %s", s.logs)
	}
}

func TestCreateLinkAliasAndExpiry(t *testing.T) {
	s := newTestServer(t)
	exp := testNow.Add(time.Hour)
	rr := s.do(t, http.MethodPost, "/links",
		`{"url":"https://example.com","alias":"launch-day","expires_at":"`+exp.Format(time.RFC3339)+`"}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rr.Code, rr.Body)
	}
	want := linkResponse{
		Code:      "launch-day",
		ShortURL:  "https://tern.example/launch-day",
		URL:       "https://example.com",
		Custom:    true,
		Status:    "active",
		CreatedAt: testNow,
		ExpiresAt: &exp,
	}
	if diff := gocmp.Diff(want, decode[linkResponse](t, rr)); diff != "" {
		t.Errorf("response mismatch (-want +got):\n%s", diff)
	}

	rr = s.do(t, http.MethodPost, "/links", `{"url":"https://example.com/other","alias":"launch-day"}`)
	if rr.Code != http.StatusConflict || decode[httpx.ErrorBody](t, rr).Error.Code != "code_taken" {
		t.Errorf("reused alias: status = %d, body %s", rr.Code, rr.Body)
	}
}

func TestCreateLinkRejects(t *testing.T) {
	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"not JSON", `{`, 400, "invalid_json"},
		{"unknown field", `{"url":"https://example.com","owner":"me"}`, 400, "invalid_json"},
		{"two objects", `{"url":"https://example.com"}{}`, 400, "invalid_json"},
		{"too large", `{"url":"https://example.com/` + strings.Repeat("a", maxBodyBytes) + `"}`, 413, "too_large"},
		{"bad scheme", `{"url":"ftp://example.com"}`, 400, "invalid_url"},
		{"private IP", `{"url":"http://10.0.0.1/admin"}`, 400, "invalid_url"},
		{"own host", `{"url":"https://tern.example/abc"}`, 400, "invalid_url"},
		{"bad alias", `{"url":"https://example.com","alias":"a b"}`, 400, "invalid_alias"},
		{"reserved alias", `{"url":"https://example.com","alias":"api"}`, 400, "invalid_alias"},
		{"past expiry", `{"url":"https://example.com","expires_at":"2020-01-01T00:00:00Z"}`, 400, "invalid_expiry"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			rr := s.do(t, http.MethodPost, "/links", tt.body)
			if rr.Code != tt.status {
				t.Fatalf("status = %d, want %d, body %s", rr.Code, tt.status, rr.Body)
			}
			if got := decode[httpx.ErrorBody](t, rr).Error.Code; got != tt.code {
				t.Errorf("error code = %q, want %q", got, tt.code)
			}
			if s.ids.next != 0 {
				t.Errorf("an ID was reserved for a rejected request")
			}
		})
	}
}

func TestCreateLinkServerErrorsHideDetails(t *testing.T) {
	s := newTestServer(t)
	s.store.failing = errors.New("pq: password authentication failed for user tern")
	rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.com"}`)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rr.Code)
	}
	if strings.Contains(rr.Body.String(), "password") {
		t.Errorf("database error leaked to the client: %s", rr.Body)
	}
	if !strings.Contains(s.logs.String(), "password authentication failed") {
		t.Errorf("database error not logged: %s", s.logs)
	}
}

func TestCreateLinkNeedsJSONContentType(t *testing.T) {
	s := newTestServer(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/links", strings.NewReader(`{"url":"https://example.com"}`))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set(testUserHeader, "1")
	rr := httptest.NewRecorder()
	s.handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnsupportedMediaType {
		t.Errorf("status = %d, want 415", rr.Code)
	}
}

func TestCreateLinkCodeSpaceExhausted(t *testing.T) {
	s := newTestServer(t)
	s.ids.err = store.ErrCodeSpaceExhausted
	if rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.com"}`); rr.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rr.Code)
	}
}

func TestGetAndDisableLink(t *testing.T) {
	s := newTestServer(t)
	created := decode[linkResponse](t, s.do(t, http.MethodPost, "/links", `{"url":"https://example.com"}`))

	rr := s.do(t, http.MethodGet, "/links/"+created.Code, "")
	if rr.Code != http.StatusOK || decode[linkResponse](t, rr).URL != "https://example.com" {
		t.Fatalf("get: status = %d, body %s", rr.Code, rr.Body)
	}

	rr = s.do(t, http.MethodDelete, "/links/"+created.Code, "")
	got := decode[linkResponse](t, rr)
	if rr.Code != http.StatusOK || got.Status != "disabled" || got.DisabledAt == nil {
		t.Fatalf("disable: status = %d, body %s", rr.Code, rr.Body)
	}
}

func TestNotFound(t *testing.T) {
	s := newTestServer(t)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		for _, code := range []string{"nope123", strings.Repeat("x", 200)} {
			if rr := s.do(t, method, "/links/"+code, ""); rr.Code != http.StatusNotFound {
				t.Errorf("%s %s: status = %d, want 404", method, code[:7], rr.Code)
			}
		}
	}
}

func TestDrainFailsReadiness(t *testing.T) {
	public, _ := url.Parse("https://tern.example")
	h := New(Deps{Store: newFakeStore(), IDs: &counterIDs{}, PublicURL: public})
	r := httpx.NewRouter(logging.New(io.Discard, true, slog.LevelInfo), httpx.RouterOptions{Timeout: time.Second, MaxInFlight: 1})
	h.Mount(r)

	h.Drain()
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("readyz while draining = %d, want 503", rr.Code)
	}
}

func TestCreateRateLimit(t *testing.T) {
	public, _ := url.Parse("https://tern.example")
	h := New(Deps{
		Store: newFakeStore(), IDs: &counterIDs{}, PublicURL: public, CreateRateLimit: 1, Sessions: fakeSessions,
		Codes: shortcode.New([4]uint32{1, 2, 3, 4}), Log: logging.New(io.Discard, true, slog.LevelInfo),
	})
	r := httpx.NewRouter(logging.New(io.Discard, true, slog.LevelInfo), httpx.RouterOptions{Timeout: time.Second, MaxInFlight: 10})
	h.Mount(r)

	s := &testServer{handler: r}
	if rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.com/1"}`); rr.Code != http.StatusCreated {
		t.Fatalf("first create = %d", rr.Code)
	}
	if rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.com/2"}`); rr.Code != http.StatusTooManyRequests {
		t.Errorf("second create = %d, want 429", rr.Code)
	}
	if rr := s.do(t, http.MethodGet, "/links/nope123", ""); rr.Code != http.StatusNotFound {
		t.Errorf("reads should not count against the create limit: %d", rr.Code)
	}
}

func TestHealthAndReady(t *testing.T) {
	s := newTestServer(t)
	if rr := s.do(t, http.MethodGet, "/healthz", ""); rr.Code != http.StatusOK {
		t.Errorf("healthz = %d", rr.Code)
	}
	if rr := s.do(t, http.MethodGet, "/readyz", ""); rr.Code != http.StatusOK {
		t.Errorf("readyz = %d", rr.Code)
	}
	s.store.failing = errors.New("database down")
	if rr := s.do(t, http.MethodGet, "/readyz", ""); rr.Code != http.StatusServiceUnavailable {
		t.Errorf("readyz with the database down = %d, want 503", rr.Code)
	}
}

func TestLinksNeedLogin(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/links", `{"url":"https://example.com"}`},
		{http.MethodGet, "/links/abc", ""},
		{http.MethodDelete, "/links/abc", ""},
	} {
		rr := s.doAs(t, 0, tc.method, tc.path, tc.body)
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("%s %s logged out: status = %d, want 401", tc.method, tc.path, rr.Code)
		}
	}
}

func TestOtherUsersLinkIsHidden(t *testing.T) {
	s := newTestServer(t)
	rr := s.doAs(t, 1, http.MethodPost, "/links", `{"url":"https://example.com","alias":"mine"}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create: status = %d, body %s", rr.Code, rr.Body)
	}
	if got := s.store.links["mine"].OwnerID; got != 1 {
		t.Errorf("OwnerID = %d, want 1", got)
	}

	// User 2 sees 404, the same as for a code that does not exist.
	if rr := s.doAs(t, 2, http.MethodGet, "/links/mine", ""); rr.Code != http.StatusNotFound {
		t.Errorf("GET as another user: status = %d, want 404", rr.Code)
	}
	if rr := s.doAs(t, 2, http.MethodDelete, "/links/mine", ""); rr.Code != http.StatusNotFound {
		t.Errorf("DELETE as another user: status = %d, want 404", rr.Code)
	}
	if s.store.links["mine"].DisabledAt != nil {
		t.Error("another user disabled the link")
	}
	if rr := s.doAs(t, 1, http.MethodGet, "/links/mine", ""); rr.Code != http.StatusOK {
		t.Errorf("GET as the owner: status = %d, want 200", rr.Code)
	}
}

func TestListLinksPages(t *testing.T) {
	s := newTestServer(t)
	for _, alias := range []string{"one", "two", "three"} {
		if rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.com","alias":"`+alias+`"}`); rr.Code != http.StatusCreated {
			t.Fatalf("create %s: %d", alias, rr.Code)
		}
	}
	s.doAs(t, 2, http.MethodPost, "/links", `{"url":"https://example.com","alias":"theirs"}`)

	var codes []string
	cursor := ""
	for range 3 {
		rr := s.do(t, http.MethodGet, "/links?limit=2&cursor="+cursor, "")
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, body %s", rr.Code, rr.Body)
		}
		page := decode[listLinksResponse](t, rr)
		for _, l := range page.Links {
			codes = append(codes, l.Code)
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	// All created at testNow, so the ID breaks the tie: newest ID first.
	if diff := gocmp.Diff([]string{"three", "two", "one"}, codes); diff != "" {
		t.Errorf("listed codes (-want +got):\n%s", diff)
	}
}

func TestListLinksBadParams(t *testing.T) {
	s := newTestServer(t)
	for _, q := range []string{"limit=0", "limit=101", "limit=x", "cursor=***", "cursor=bm9wZQ"} {
		if rr := s.do(t, http.MethodGet, "/links?"+q, ""); rr.Code != http.StatusBadRequest {
			t.Errorf("?%s: status = %d, want 400", q, rr.Code)
		}
	}
}
