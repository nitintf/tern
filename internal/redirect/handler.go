package redirect

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/nitintf/tern/internal/clicks"
	"github.com/nitintf/tern/internal/link"
)

// How long browsers and the CDN may keep each answer (Cache-Control
// max-age). A redirect is kept briefly, so disabling a link takes effect
// within a minute even where a purge cannot reach.
const (
	maxAgeRedirect = 60 * time.Second
	maxAgeNotFound = 10 * time.Second
	maxAgeGone     = 60 * time.Second
)

// CacheHeader names the layer that answered (memory, redis or postgres).
// It is there to watch the caches work, in curl and in load tests.
const CacheHeader = "X-Tern-Cache"

// Pinger reports whether the database answers. *postgres.Store has it.
type Pinger interface {
	Ping(ctx context.Context) error
}

// ClickRecorder takes a click without waiting. *clicks.Publisher has it.
type ClickRecorder interface {
	Record(c clicks.Click)
}

// Deps are what the Handler needs.
type Deps struct {
	Resolver *Resolver
	// DB is checked by /readyz. Redis is not: without it redirects are
	// slower, not broken, so the instance should keep taking traffic.
	DB Pinger
	// HomeURL is where / redirects, such as the web app. Empty: / is a 404.
	HomeURL string
	// Clicks records each redirect. Nil: clicks are not recorded.
	Clicks ClickRecorder
	// VisitorKey keys clicks.Visitor. Required when Clicks is set.
	VisitorKey []byte
	// CountryHeader is the header the CDN puts the visitor's country in,
	// such as CF-IPCountry. Empty: country is unknown.
	CountryHeader string
	// CityHeader and RegionHeader name the visitor's city and region,
	// such as CF-IPCity and CF-Region. Empty: unknown.
	CityHeader   string
	RegionHeader string
	Log          *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Handler serves GET and HEAD /{code}.
type Handler struct {
	deps     Deps
	pages    pages
	draining atomic.Bool
}

// New returns a Handler.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	return &Handler{deps: d, pages: newPages(d.HomeURL)}
}

// Mount adds the routes to r. /healthz comes from httpx.NewRouter.
func (h *Handler) Mount(r chi.Router) {
	r.Get("/readyz", h.ready)
	r.Get("/", h.home)
	r.Head("/", h.home)
	r.Get("/{code}", h.serve)
	r.Head("/{code}", h.serve)
	// Anything else, such as /a/b, is not a short link.
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		h.page(w, http.StatusNotFound, maxAgeNotFound, h.pages.notFound)
	})
}

// Drain makes /readyz fail from now on, so load balancers stop sending
// new requests before the server shuts down.
func (h *Handler) Drain() { h.draining.Store(true) }

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.draining.Load() {
		http.Error(w, "draining", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if err := h.deps.DB.Ping(ctx); err != nil {
		h.deps.Log.Warn("not ready", "err", err)
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	_, _ = w.Write([]byte("ok\n"))
}

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	if h.deps.HomeURL == "" {
		h.page(w, http.StatusNotFound, maxAgeNotFound, h.pages.notFound)
		return
	}
	setMaxAge(w, maxAgeRedirect)
	http.Redirect(w, r, h.deps.HomeURL, http.StatusFound)
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	// Something no link could have as its code, such as favicon.ico or a
	// path probe, is answered without a lookup.
	if !validCode(code) {
		h.page(w, http.StatusNotFound, maxAgeNotFound, h.pages.notFound)
		return
	}

	l, src, err := h.deps.Resolver.Resolve(r.Context(), code)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return // the client went away; nobody is reading
		}
		h.deps.Log.Error("lookup failed", "code", code, "err", err)
		w.Header().Set("Retry-After", "5")
		h.page(w, http.StatusServiceUnavailable, 0, h.pages.unavailable)
		return
	}
	w.Header().Set(CacheHeader, src.String())

	if !l.Found {
		h.page(w, http.StatusNotFound, maxAgeNotFound, h.pages.notFound)
		return
	}
	now := h.deps.Now()
	switch l.Status(now) {
	case link.StatusDisabled:
		if l.Blocked {
			h.page(w, http.StatusGone, maxAgeGone, h.pages.blocked)
			return
		}
		h.page(w, http.StatusGone, maxAgeGone, h.pages.disabled)
	case link.StatusExpired:
		h.page(w, http.StatusGone, maxAgeGone, h.pages.expired)
	default:
		// A link that expires soon is cached only until it expires.
		maxAge := maxAgeRedirect
		if !l.ExpiresAt.IsZero() {
			maxAge = min(maxAge, l.ExpiresAt.Sub(now))
		}
		country := h.country(r)
		dest := l.Targets.Pick(l.URL, r.UserAgent(), country)
		if l.Targets.IsZero() {
			setMaxAge(w, maxAge)
		} else {
			// The answer depends on the visitor's device and country. A
			// shared cache would give the first visitor's answer to
			// everyone, so only their own browser may keep it. Vary on
			// User-Agent instead would split the edge cache per browser
			// version and make it useless anyway.
			setPrivateMaxAge(w, maxAge)
		}
		// Location is a URL as saved: internal/link checked it when the
		// link was made, so it is an absolute http or https URL.
		w.Header().Set("Location", dest)
		w.Header().Set("Referrer-Policy", "unsafe-url")
		w.WriteHeader(http.StatusFound)
		// HEAD is link checkers and previews, not people following a link.
		if h.deps.Clicks != nil && r.Method == http.MethodGet {
			h.recordClick(r, code, l, dest, country, now)
		}
	}
}

// country is the visitor's ISO country code from the CDN's header, or
// empty. The router only trusts forwarded headers from trusted proxies,
// and main ignores CountryHeader without them.
func (h *Handler) country(r *http.Request) string {
	if h.deps.CountryHeader == "" {
		return ""
	}
	cc := strings.ToUpper(r.Header.Get(h.deps.CountryHeader))
	if len(cc) != 2 || cc == "XX" || cc == "T1" { // Cloudflare: unknown, Tor
		return ""
	}
	return cc
}

func (h *Handler) recordClick(r *http.Request, code string, l Lookup, dest, country string, now time.Time) {
	ua := r.UserAgent()
	c := clicks.Click{
		ID:          uuid.Must(uuid.NewV7()),
		OccurredAt:  now,
		Code:        code,
		LinkID:      l.LinkID,
		OwnerID:     l.OwnerID,
		Referrer:    r.Referer(),
		UserAgent:   ua,
		Visitor:     clicks.Visitor(h.deps.VisitorKey, now, middleware.GetClientIP(r.Context()), ua),
		Country:     country,
		Trigger:     clicks.TriggerLink,
		Destination: dest,
	}
	if country != "" { // a city without its country is ambiguous: Springfield
		c.City = place(r, h.deps.CityHeader)
		c.Region = place(r, h.deps.RegionHeader)
	}
	// The QR codes the dashboard makes add ?qr=1 to the short link.
	if r.URL.Query().Get("qr") == "1" {
		c.Trigger = clicks.TriggerQR
	}
	h.deps.Clicks.Record(c)
}

// place reads a city or region header. Cloudflare sends names as UTF-8;
// anything that isn't is dropped rather than stored garbled.
func place(r *http.Request, header string) string {
	if header == "" {
		return ""
	}
	v := strings.TrimSpace(r.Header.Get(header))
	if !utf8.ValidString(v) {
		return ""
	}
	return v
}

// setMaxAge lets browsers and the CDN keep the answer for d; less than a
// second means not at all.
func setMaxAge(w http.ResponseWriter, d time.Duration) {
	if d < time.Second {
		w.Header().Set("Cache-Control", "no-store")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(int(d/time.Second)))
}

// setPrivateMaxAge lets only the visitor's browser keep the answer.
func setPrivateMaxAge(w http.ResponseWriter, d time.Duration) {
	if d < time.Second {
		w.Header().Set("Cache-Control", "no-store")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age="+strconv.Itoa(int(d/time.Second)))
}

func (h *Handler) page(w http.ResponseWriter, status int, maxAge time.Duration, body []byte) {
	setMaxAge(w, maxAge)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// validCode reports whether code could be a generated code or a custom
// alias: 3 to 50 letters, digits, - and _. It is a cheap filter before
// the caches, not the full alias rules in internal/link.
func validCode(code string) bool {
	if len(code) < link.MinAliasLength || len(code) > link.MaxAliasLength {
		return false
	}
	for i := 0; i < len(code); i++ {
		switch c := code[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// pages are the bodies of the answers that are not redirects, rendered
// once at startup.
type pages struct {
	notFound, expired, disabled, blocked, unavailable []byte
}

func newPages(homeURL string) pages {
	return pages{
		notFound: renderPage(homeURL, "404", "This link doesn't exist", "Check the address for typos. Short links are case-sensitive."),
		expired:  renderPage(homeURL, "410", "This link has expired", "Its owner set it to stop working after a while."),
		disabled: renderPage(homeURL, "410", "This link was turned off", "Its owner disabled it."),
		// Says nothing of where it went: the point is that people don't go.
		blocked:     renderPage(homeURL, "410", "This link was blocked", "Google Safe Browsing reports its destination as phishing or malware, so Tern no longer sends anyone there."),
		unavailable: renderPage(homeURL, "503", "Something went wrong", "We couldn't look this link up just now. Try again in a few seconds."),
	}
}

func renderPage(homeURL, status, title, body string) []byte {
	home := ""
	if homeURL != "" {
		home = fmt.Sprintf(`<a href="%s">Go to Tern</a>`, html.EscapeString(homeURL))
	}
	return fmt.Appendf(nil, `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>%[2]s · Tern</title>
<style>
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #efeeea; color: #0d110f; font: 16px/1.5 system-ui, sans-serif; }
  main { max-width: 28rem; padding: 2rem; }
  p.k { margin: 0 0 .75rem; font-size: 13px; letter-spacing: .04em; text-transform: uppercase; color: #e8553a; }
  h1 { margin: 0 0 .5rem; font-size: 28px; font-weight: 500; letter-spacing: -.02em; }
  p { margin: 0 0 1.5rem; color: #545a57; }
  a { display: inline-block; padding: .75rem 1.25rem; background: #e8553a; color: #0d110f; text-decoration: none; font-size: 13px; text-transform: uppercase; }
</style>
<main>
  <p class="k">%[1]s</p>
  <h1>%[2]s</h1>
  <p>%[3]s</p>
  %[4]s
</main>
</html>
`, status, html.EscapeString(title), html.EscapeString(body), home)
}
