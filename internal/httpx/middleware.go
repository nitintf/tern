package httpx

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httplog/v3"
	"github.com/go-chi/httprate"
	"github.com/google/uuid"

	"github.com/nitintf/tern/internal/logging"
)

// Middleware wraps a handler with extra behaviour.
type Middleware = func(http.Handler) http.Handler

// RouterOptions tunes the middleware NewRouter installs.
type RouterOptions struct {
	// JSONLogs must match how the logger was built (logging.New).
	JSONLogs bool
	// Timeout is the deadline for each request, database calls included.
	// When it passes, the request's context is cancelled and the client
	// gets a 504.
	Timeout time.Duration
	// TrustedProxies are the CIDRs of load balancers in front. Empty means
	// the server faces clients directly.
	TrustedProxies []string
	// RateLimit is how many requests per minute one client IP may make
	// across all routes. 0 turns it off.
	RateLimit int
	// SkipLog, if set, leaves out of the request log the requests it
	// returns true for. The redirect service skips its redirects: at
	// thousands a second, a line each would cost more than the redirect.
	SkipLog func(r *http.Request, status int) bool
	// MaxInFlight caps requests handled at once. Past it, requests wait
	// up to Timeout for a slot and then get a 429, so a traffic spike
	// cannot exhaust memory or the database pool.
	MaxInFlight int
}

// NewRouter returns a chi router with the middleware every Tern server
// uses, in this order:
//
//  1. Heartbeat answers GET /healthz before anything else runs, so
//     liveness probes are cheap and never logged.
//  2. RequestID gives the request a new UUID and echoes it in the
//     X-Request-Id response header.
//  3. The client IP is recorded for logs (and later, rate limits). Behind
//     trusted proxies it comes from the X-Forwarded-For hops they added;
//     otherwise from the TCP connection. Headers from anyone else are
//     ignored, so a client cannot claim another address.
//  4. RequestLogger writes one log line per request, and recovers panics
//     into a 500 with the stack trace in that line.
//  5. RateLimit caps requests per client IP, if RouterOptions.RateLimit
//     is set. Routes can add stricter limits of their own.
//  6. Throttle limits requests in flight, whoever sends them.
//  7. Timeout gives each request a deadline.
func NewRouter(log *slog.Logger, o RouterOptions) chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.Heartbeat("/healthz"))
	r.Use(newRequestID, middleware.RequestID, echoRequestID)
	if len(o.TrustedProxies) > 0 {
		r.Use(middleware.ClientIPFromXFF(o.TrustedProxies...))
	} else {
		r.Use(middleware.ClientIPFromRemoteAddr)
	}
	r.Use(httplog.RequestLogger(log, &httplog.Options{
		Level:         slog.LevelInfo,
		Schema:        logging.Schema(o.JSONLogs),
		RecoverPanics: true,
		// Readiness probes succeed every few seconds; log only failures.
		Skip: func(r *http.Request, status int) bool {
			if r.URL.Path == "/readyz" && status == http.StatusOK {
				return true
			}
			return o.SkipLog != nil && o.SkipLog(r, status)
		},
	}))
	if o.RateLimit > 0 {
		r.Use(RateLimit(o.RateLimit, time.Minute))
	}
	r.Use(middleware.ThrottleBacklog(o.MaxInFlight, o.MaxInFlight, o.Timeout))
	r.Use(middleware.Timeout(o.Timeout))

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})
	return r
}

// newRequestID gives every request a fresh UUIDv7 before
// middleware.RequestID reads the header. Incoming IDs are ignored: a
// client cannot choose its ID, so there is nothing to validate. UUIDv7
// starts with a timestamp, so IDs sort by time.
func newRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set(middleware.RequestIDHeader, uuid.Must(uuid.NewV7()).String())
		next.ServeHTTP(w, r)
	})
}

// echoRequestID returns the request ID to the client, so a user reporting
// a problem can quote it and it can be found in the logs.
func echoRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(middleware.RequestIDHeader, middleware.GetReqID(r.Context()))
		next.ServeHTTP(w, r)
	})
}

// RateLimit allows each client IP limit requests per window, then answers
// 429 with a Retry-After header until the window moves on. It must run
// after NewRouter's client IP middleware, which it reads.
//
// Counters live in this process's memory, so with N instances a client
// gets up to N times the limit. A Redis-backed counter
// (github.com/go-chi/httprate-redis) shares them when that matters.
func RateLimit(limit int, window time.Duration) Middleware {
	return httprate.LimitBy(limit, window, clientIPKey,
		httprate.WithLimitHandler(func(w http.ResponseWriter, _ *http.Request) {
			WriteError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, slow down")
		}),
	)
}

// clientIPKey keys rate limits by the client IP from ClientIPFrom*.
// httprate.KeyByRealIP would trust X-Forwarded-For from anyone.
func clientIPKey(r *http.Request) (string, error) {
	if ip := middleware.GetClientIP(r.Context()); ip != "" {
		return httprate.CanonicalizeIP(ip), nil
	}
	return r.RemoteAddr, nil
}
