// Package api is the links API: create, read and disable short links.
//
// It depends on small interfaces, declared here, rather than on Postgres
// directly, so tests run against in-memory fakes.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httplog/v3"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/idempotency"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/safety"
	"github.com/nitintf/tern/internal/store"
)

// Store is what the API needs from storage. *postgres.Store implements it.
type Store interface {
	CreateLink(ctx context.Context, l link.Link) (link.Link, error)
	GetLinkByCode(ctx context.Context, code string) (link.Link, error)
	// ListLinks returns up to limit of ownerID's links, newest first,
	// after the cursor (nil for the first page).
	ListLinks(ctx context.Context, ownerID int64, after *store.LinkCursor, limit int) ([]link.Link, error)
	// DisableLink turns the link off if ownerID owns it, and returns
	// store.ErrNotFound if not.
	DisableLink(ctx context.Context, code string, ownerID int64, now time.Time) (link.Link, error)
	Ping(ctx context.Context) error
}

// IDSource hands out unique link IDs. *shortcode.Allocator implements it.
type IDSource interface {
	Next(ctx context.Context) (uint64, error)
}

// Encoder turns an ID into a short code. *shortcode.Codec implements it.
type Encoder interface {
	Encode(n uint64) (string, error)
}

// Deps is everything the API needs. main builds it.
type Deps struct {
	Store     Store
	IDs       IDSource
	Codes     Encoder
	PublicURL *url.URL // where short links are served
	Log       *slog.Logger

	// Sessions loads the logged-in user for /links routes, which every
	// handler reads with auth.UserFrom. main passes the auth Service's
	// Middleware; tests pass one that sets a user directly.
	Sessions func(http.Handler) http.Handler

	// Idempotency stores Idempotency-Key responses for POST /links. Nil
	// turns idempotency keys off.
	Idempotency idempotency.Store

	// Safety checks each new link's URL against Google Safe Browsing and
	// refuses unsafe ones. Nil skips the check; the worker's rescan still
	// catches unsafe links within a minute or so.
	Safety safety.Checker

	// Stats serves GET /stats and GET /links/{code}/stats. Nil: those
	// routes do not exist, and the dashboard says stats aren't recorded.
	Stats StatsReader

	// CreateRateLimit is how many links one client IP may create per
	// minute, on top of the router-wide limit. 0 turns it off.
	CreateRateLimit int

	// Now returns the current time. Tests set it; nil means time.Now.
	Now func() time.Time
}

// Handler serves the API.
type Handler struct {
	Deps
	ownHosts []string
	draining atomic.Bool // set once shutdown starts
}

// New returns a Handler.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Handler{Deps: d, ownHosts: []string{d.PublicURL.Hostname()}}
}

// Mount adds the API's routes to r. The shared middleware, including
// /healthz, comes from httpx.NewRouter.
func (h *Handler) Mount(r chi.Router) {
	// /healthz says the process is up; /readyz says it can serve traffic.
	// Kubernetes restarts a pod that fails the first, and stops sending
	// requests to one that fails the second.
	r.Get("/readyz", h.ready)

	create := []func(http.Handler) http.Handler{middleware.AllowContentType("application/json")}
	if h.CreateRateLimit > 0 {
		// Creating links is the expensive, abusable call: limit it harder.
		create = append(create, httpx.RateLimit(h.CreateRateLimit, time.Minute))
	}
	if h.Idempotency != nil {
		// After the rate limit, so replays count against it too.
		create = append(create, idempotency.Middleware(h.Idempotency, h.Now, userScope))
	}

	r.Route("/links", func(r chi.Router) {
		// Every links route needs a logged-in user.
		if h.Sessions != nil {
			r.Use(h.Sessions)
		}
		r.Use(auth.RequireUser)

		r.Get("/", h.listLinks)
		r.With(create...).Post("/", h.createLink)
		r.Get("/{code}", h.getLink)
		r.Delete("/{code}", h.disableLink)
		if h.Stats != nil {
			r.Get("/{code}/stats", h.linkStats)
		}
	})

	if h.Stats != nil {
		r.Group(func(r chi.Router) {
			if h.Sessions != nil {
				r.Use(h.Sessions)
			}
			r.Use(auth.RequireUser)
			r.Get("/stats", h.allStats)
		})
	}
}

// userScope keeps each user's idempotency keys apart. RequireUser runs
// first, so there is always a user.
func userScope(r *http.Request) string {
	u, _ := auth.UserFrom(r.Context())
	return "u" + strconv.FormatInt(u.ID, 10)
}

// Drain makes /readyz fail from now on, so load balancers stop sending
// new requests. main calls it when shutdown starts, then waits a moment
// before closing connections.
func (h *Handler) Drain() { h.draining.Store(true) }

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	if h.draining.Load() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "draining", "shutting down")
		return
	}
	if err := h.Store.Ping(r.Context()); err != nil {
		_ = httplog.SetError(r.Context(), err)
		httpx.WriteError(w, http.StatusServiceUnavailable, "not_ready", "database unreachable")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
