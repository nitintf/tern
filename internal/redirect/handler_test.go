package redirect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/nitintf/tern/internal/cache"
	"github.com/nitintf/tern/internal/clicks"
	"github.com/nitintf/tern/internal/link"
)

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

var testNow = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func newTestServer(t *testing.T, links *fakeLinks, home string) http.Handler {
	t.Helper()
	h := New(Deps{
		Resolver: NewResolver(ResolverConfig{Links: links, Memory: cache.New[Lookup](100)}),
		DB:       pinger{},
		HomeURL:  home,
		Now:      func() time.Time { return testNow },
	})
	r := chi.NewRouter()
	h.Mount(r)
	return r
}

func do(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequestWithContext(context.Background(), method, path, nil))
	return rr
}

func ptr(t time.Time) *time.Time { return &t }

func TestServe(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{
		"abc1234":    {Code: "abc1234", URL: "https://example.com/a?b=c"},
		"soon-gone":  {Code: "soon-gone", URL: "https://example.com/s", ExpiresAt: ptr(testNow.Add(20 * time.Second))},
		"old-one":    {Code: "old-one", URL: "https://example.com/o", ExpiresAt: ptr(testNow.Add(-time.Hour))},
		"turned-off": {Code: "turned-off", URL: "https://example.com/t", DisabledAt: ptr(testNow.Add(-time.Hour)), DisabledReason: link.ReasonOwner},
		"phish":      {Code: "phish", URL: "https://phish.example/t", DisabledAt: ptr(testNow.Add(-time.Hour)), DisabledReason: link.ReasonPhishing},
	}}
	srv := newTestServer(t, links, "")

	tests := []struct {
		name, method, path string
		status             int
		location, cacheCtl string
		body               string
	}{
		{"redirect", "GET", "/abc1234", 302, "https://example.com/a?b=c", "public, max-age=60", ""},
		{"head", "HEAD", "/abc1234", 302, "https://example.com/a?b=c", "public, max-age=60", ""},
		{"expiring soon", "GET", "/soon-gone", 302, "https://example.com/s", "public, max-age=20", ""},
		{"expired", "GET", "/old-one", 410, "", "public, max-age=60", "expired"},
		{"disabled", "GET", "/turned-off", 410, "", "public, max-age=60", "turned off"},
		{"blocked", "GET", "/phish", 410, "", "public, max-age=60", "was blocked"},
		{"unknown", "GET", "/nope123", 404, "", "public, max-age=10", "This link"},
		{"case-sensitive", "GET", "/ABC1234", 404, "", "public, max-age=10", ""},
		{"not a code", "GET", "/favicon.ico", 404, "", "public, max-age=10", ""},
		{"too short", "GET", "/ab", 404, "", "public, max-age=10", ""},
		{"nested path", "GET", "/abc1234/x", 404, "", "public, max-age=10", ""},
		{"root without home", "GET", "/", 404, "", "public, max-age=10", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := do(srv, tt.method, tt.path)
			if rr.Code != tt.status {
				t.Fatalf("status = %d, want %d", rr.Code, tt.status)
			}
			if got := rr.Header().Get("Location"); got != tt.location {
				t.Errorf("Location = %q, want %q", got, tt.location)
			}
			if got := rr.Header().Get("Cache-Control"); got != tt.cacheCtl {
				t.Errorf("Cache-Control = %q, want %q", got, tt.cacheCtl)
			}
			if !strings.Contains(rr.Body.String(), tt.body) {
				t.Errorf("body does not mention %q", tt.body)
			}
		})
	}

	// Malformed codes never reached a cache or the database.
	before := links.reads.Load()
	do(srv, "GET", "/robots.txt")
	do(srv, "GET", "/"+strings.Repeat("a", 51))
	if links.reads.Load() != before {
		t.Error("a malformed code was looked up")
	}
}

func TestServeReportsLayer(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{"abc1234": {Code: "abc1234", URL: "https://example.com/"}}}
	srv := newTestServer(t, links, "")
	for _, want := range []string{"postgres", "memory"} {
		if got := do(srv, "GET", "/abc1234").Header().Get(CacheHeader); got != want {
			t.Errorf("%s = %q, want %q", CacheHeader, got, want)
		}
	}
}

func TestServeDatabaseDown(t *testing.T) {
	links := &fakeLinks{err: errors.New("replica down")}
	rr := do(newTestServer(t, links, ""), "GET", "/abc1234")
	if rr.Code != http.StatusServiceUnavailable || rr.Header().Get("Cache-Control") != "no-store" || rr.Header().Get("Retry-After") == "" {
		t.Fatalf("got %d, Cache-Control %q; want an uncached 503 with Retry-After", rr.Code, rr.Header().Get("Cache-Control"))
	}
}

func TestHome(t *testing.T) {
	rr := do(newTestServer(t, &fakeLinks{}, "https://app.example/"), "GET", "/")
	if rr.Code != http.StatusFound || rr.Header().Get("Location") != "https://app.example/" {
		t.Fatalf("GET / = %d to %q", rr.Code, rr.Header().Get("Location"))
	}
}

func TestReady(t *testing.T) {
	h := New(Deps{Resolver: NewResolver(ResolverConfig{Links: &fakeLinks{}}), DB: pinger{}})
	r := chi.NewRouter()
	h.Mount(r)
	if rr := do(r, "GET", "/readyz"); rr.Code != http.StatusOK {
		t.Fatalf("ready = %d", rr.Code)
	}
	h.Drain()
	if rr := do(r, "GET", "/readyz"); rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("draining: ready = %d, want 503", rr.Code)
	}

	down := New(Deps{Resolver: h.deps.Resolver, DB: pinger{err: errors.New("down")}})
	r = chi.NewRouter()
	down.Mount(r)
	if rr := do(r, "GET", "/readyz"); rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("database down: ready = %d, want 503", rr.Code)
	}
}

type clickLog struct{ got []clicks.Click }

func (c *clickLog) Record(cl clicks.Click) { c.got = append(c.got, cl) }

func TestServeRecordsClicks(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{
		"abc1234": {ID: 9, Code: "abc1234", URL: "https://example.com/", OwnerID: 3},
		"old-one": {ID: 10, Code: "old-one", URL: "https://example.com/", ExpiresAt: ptr(testNow.Add(-time.Hour))},
	}}
	log := &clickLog{}
	h := New(Deps{
		Resolver:      NewResolver(ResolverConfig{Links: links, Memory: cache.New[Lookup](100)}),
		DB:            pinger{},
		Now:           func() time.Time { return testNow },
		Clicks:        log,
		VisitorKey:    []byte("k"),
		CountryHeader: "CF-IPCountry",
		CityHeader:    "CF-IPCity",
		RegionHeader:  "CF-Region",
	})
	r := chi.NewRouter()
	h.Mount(r)

	req := httptest.NewRequestWithContext(context.Background(), "GET", "/abc1234", nil)
	req.Header.Set("CF-IPCity", "Mumbai")
	req.Header.Set("CF-Region", "Maharashtra")
	req.Header.Set("Referer", "https://news.example/")
	req.Header.Set("User-Agent", "Firefox")
	req.Header.Set("CF-IPCountry", "IN")
	r.ServeHTTP(httptest.NewRecorder(), req)
	do(r, "HEAD", "/abc1234") // a link checker, not a click
	do(r, "GET", "/old-one")  // 410: nobody was redirected
	do(r, "GET", "/nope1234") // 404

	if len(log.got) != 1 {
		t.Fatalf("recorded %d clicks, want 1", len(log.got))
	}
	c := log.got[0]
	if c.Code != "abc1234" || c.LinkID != 9 || c.OwnerID != 3 || c.Referrer != "https://news.example/" ||
		c.UserAgent != "Firefox" || c.Country != "IN" || len(c.Visitor) != 16 || !c.OccurredAt.Equal(testNow) ||
		c.Trigger != clicks.TriggerLink || c.Destination != "https://example.com/" || c.City != "Mumbai" || c.Region != "Maharashtra" {
		t.Errorf("click = %+v", c)
	}

	// A city without a country could be any Springfield: dropped.
	req = httptest.NewRequestWithContext(context.Background(), "GET", "/abc1234", nil)
	req.Header.Set("User-Agent", "Firefox")
	req.Header.Set("CF-IPCity", "Springfield")
	r.ServeHTTP(httptest.NewRecorder(), req)
	if got := log.got[len(log.got)-1]; got.City != "" || got.Region != "" {
		t.Errorf("without a country: city %q, region %q, want both empty", got.City, got.Region)
	}

	do(r, "GET", "/abc1234?qr=1")
	if got := log.got[len(log.got)-1].Trigger; got != clicks.TriggerQR {
		t.Errorf("trigger of a QR scan = %q, want qr", got)
	}
}

func TestServeTargets(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{
		"app": {ID: 9, Code: "app", URL: "https://example.com/", Targets: link.Targets{
			IOS: "https://apps.apple.com/app/id1",
			Geo: map[string]string{"DE": "https://example.de/"},
		}},
		"plain": {ID: 10, Code: "plain", URL: "https://example.com/"},
	}}
	h := New(Deps{
		Resolver:      NewResolver(ResolverConfig{Links: links, Memory: cache.New[Lookup](100)}),
		DB:            pinger{},
		Now:           func() time.Time { return testNow },
		CountryHeader: "CF-IPCountry",
	})
	r := chi.NewRouter()
	h.Mount(r)
	get := func(path, ua, country string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), "GET", path, nil)
		req.Header.Set("User-Agent", ua)
		if country != "" {
			req.Header.Set("CF-IPCountry", country)
		}
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		return rr
	}
	for _, tt := range []struct{ ua, country, want string }{
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X)", "DE", "https://apps.apple.com/app/id1"},
		{"Mozilla/5.0 (Macintosh)", "de", "https://example.de/"},
		{"Mozilla/5.0 (Macintosh)", "XX", "https://example.com/"},
		{"Mozilla/5.0 (Macintosh)", "", "https://example.com/"},
	} {
		rr := get("/app", tt.ua, tt.country)
		if got := rr.Header().Get("Location"); got != tt.want {
			t.Errorf("%s in %q: Location %s, want %s", tt.ua, tt.country, got, tt.want)
		}
		if cc := rr.Header().Get("Cache-Control"); cc != "private, max-age=60" {
			t.Errorf("a targeted link's Cache-Control = %q; the edge must not share it", cc)
		}
	}
	if cc := get("/plain", "x", "").Header().Get("Cache-Control"); cc != "public, max-age=60" {
		t.Errorf("an untargeted link's Cache-Control = %q", cc)
	}
}
