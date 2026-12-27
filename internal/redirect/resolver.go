// Package redirect serves short links: it looks a code up and answers 302
// to the link's destination, or 404 or 410.
//
// A lookup tries three places, fastest first:
//
//  1. memory: an LRU cache in this process. No network.
//  2. Redis Cluster: shared by every redirect instance.
//  3. the Postgres replica: the source of truth, and the slowest.
//
// Each layer remembers misses too ("this code does not exist"), for a
// shorter time, so a code nobody has created does not reach Postgres on
// every request.
//
// When many requests miss memory for the same code at once, as when a
// link goes viral or its entry expires under load, only one of them asks
// Redis and Postgres; the rest wait for its answer (singleflight).
package redirect

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/nitintf/tern/internal/cache"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/store"
)

// Lookup is what a lookup learned about a code: little enough to cache in
// every layer. The link's status is worked out when a request is served,
// from ExpiresAt and Disabled, so a cached Lookup never goes stale just
// because time passed.
type Lookup struct {
	// Found is false when no link has this code.
	Found bool
	// URL is the destination.
	URL string
	// ExpiresAt is when the link stops working. Zero means never.
	ExpiresAt time.Time
	// Disabled is true when the link was turned off.
	Disabled bool
	// Blocked is true when Tern disabled the link because its
	// destination is unsafe. Disabled is true too.
	Blocked bool
	// Targets send some visitors elsewhere than URL.
	Targets link.Targets
	// LinkID and OwnerID go into click events.
	LinkID  uint64
	OwnerID int64
}

// Status reports whether the looked-up link redirects at time now.
func (l Lookup) Status(now time.Time) link.Status {
	switch {
	case l.Disabled:
		return link.StatusDisabled
	case !l.ExpiresAt.IsZero() && !now.Before(l.ExpiresAt):
		return link.StatusExpired
	default:
		return link.StatusActive
	}
}

func lookupOf(l link.Link) Lookup {
	lk := Lookup{
		Found: true, URL: l.URL, LinkID: l.ID, OwnerID: l.OwnerID, Targets: l.Targets,
		Disabled: l.DisabledAt != nil, Blocked: l.DisabledAt != nil && l.DisabledReason.Blocked(),
	}
	if l.ExpiresAt != nil {
		lk.ExpiresAt = *l.ExpiresAt
	}
	return lk
}

// Source names the layer that answered a lookup.
type Source int

// The layers, fastest first.
const (
	SourceMemory Source = iota
	SourceRedis
	SourcePostgres
)

func (s Source) String() string {
	switch s {
	case SourceMemory:
		return "memory"
	case SourceRedis:
		return "redis"
	case SourcePostgres:
		return "postgres"
	default:
		return fmt.Sprintf("Source(%d)", int(s))
	}
}

// Links reads links from Postgres. *postgres.Store satisfies it.
type Links interface {
	// GetLinkByCode returns store.ErrNotFound when no link has code.
	GetLinkByCode(ctx context.Context, code string) (link.Link, error)
}

// Remote is the shared cache: Redis Cluster in production.
type Remote interface {
	// Get reports ok false, with no error, when the code is not cached.
	Get(ctx context.Context, code string) (l Lookup, ok bool, err error)
	Set(ctx context.Context, code string, l Lookup, ttl time.Duration) error
}

// TTLs says how long each layer keeps an answer. A found link can be kept
// longer than a miss: a miss may turn into a link any moment (a new
// custom alias, or a link the replica has not received yet).
type TTLs struct {
	Memory     time.Duration
	MemoryMiss time.Duration
	Remote     time.Duration
	RemoteMiss time.Duration
}

// DefaultTTLs let a disabled link keep redirecting for up to about 12
// minutes (Remote with its jitter, then Memory, then the CDN's minute),
// until the worker purges caches when a link changes. With purging in
// place, Remote can grow to hours.
var DefaultTTLs = TTLs{
	Memory:     30 * time.Second,
	MemoryMiss: 5 * time.Second,
	Remote:     10 * time.Minute,
	RemoteMiss: 15 * time.Second,
}

// ResolverConfig wires a Resolver. Only Links is required.
type ResolverConfig struct {
	Links Links
	// Memory is the in-process cache. Nil turns that layer off.
	Memory *cache.LRU[Lookup]
	// Remote is the shared cache. Nil turns that layer off.
	Remote Remote
	TTLs   TTLs
	// LookupTimeout bounds a shared Redis and Postgres lookup. It is not
	// tied to any one request, so one client giving up does not fail the
	// others waiting on the same lookup.
	LookupTimeout time.Duration
	// RemoteTimeout bounds each Redis call within a lookup, so a slow or
	// dead Redis node leaves most of LookupTimeout for Postgres.
	RemoteTimeout time.Duration
	// RemoteBackoff is how long Redis is skipped after a call to it fails.
	// While a node is down, only one lookup per RemoteBackoff pays its
	// timeout; the rest go straight to Postgres.
	RemoteBackoff time.Duration
	Log           *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Resolver finds what a code points to, through the cache layers.
type Resolver struct {
	cfg     ResolverConfig
	flights singleflight.Group
	// remoteDownUntil is when to try Redis again after a failure, in Unix
	// nanoseconds: a minimal circuit breaker.
	remoteDownUntil atomic.Int64
	// lastRemoteWarn throttles "redis failed" logs to one per
	// remoteWarnEvery: when Redis is down, every request would log.
	lastRemoteWarn atomic.Int64
}

const remoteWarnEvery = 10 * time.Second

// NewResolver returns a Resolver.
func NewResolver(cfg ResolverConfig) *Resolver {
	if cfg.LookupTimeout <= 0 {
		cfg.LookupTimeout = 2 * time.Second
	}
	if cfg.RemoteTimeout <= 0 {
		cfg.RemoteTimeout = 100 * time.Millisecond
	}
	if cfg.RemoteBackoff <= 0 {
		cfg.RemoteBackoff = time.Second
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.TTLs == (TTLs{}) {
		cfg.TTLs = DefaultTTLs
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Resolver{cfg: cfg}
}

type flightResult struct {
	lookup Lookup
	source Source
}

// Resolve looks code up, fastest layer first. An error means the code
// could not be looked up at all (Postgres failed); a code that does not
// exist is a Lookup with Found false, not an error.
func (r *Resolver) Resolve(ctx context.Context, code string) (Lookup, Source, error) {
	if r.cfg.Memory != nil {
		if l, ok := r.cfg.Memory.Get(code); ok {
			return l, SourceMemory, nil
		}
	}

	// One lookup per code at a time; concurrent callers share its result.
	// It runs on a context of its own: the first caller's context would
	// cancel the lookup for everyone if that one client went away.
	ch := r.flights.DoChan(code, func() (any, error) {
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.cfg.LookupTimeout)
		defer cancel()
		return r.lookup(lctx, code)
	})
	select {
	case res := <-ch:
		if res.Err != nil {
			return Lookup{}, SourcePostgres, res.Err
		}
		fr := res.Val.(flightResult)
		return fr.lookup, fr.source, nil
	case <-ctx.Done():
		return Lookup{}, SourcePostgres, ctx.Err()
	}
}

// lookup asks Redis, then Postgres, and fills the caches it missed.
func (r *Resolver) lookup(ctx context.Context, code string) (flightResult, error) {
	useRemote := r.remoteUp()
	if useRemote {
		rctx, cancel := context.WithTimeout(ctx, r.cfg.RemoteTimeout)
		l, ok, err := r.cfg.Remote.Get(rctx, code)
		cancel()
		switch {
		case err != nil:
			r.remoteFailed("redis get failed; reading postgres until it answers", err)
			useRemote = false
		case ok:
			r.remember(code, l)
			return flightResult{l, SourceRedis}, nil
		}
	}

	ln, err := r.cfg.Links.GetLinkByCode(ctx, code)
	var l Lookup
	switch {
	case err == nil:
		l = lookupOf(ln)
	case errors.Is(err, store.ErrNotFound):
		l = Lookup{}
	default:
		// Not cached: the next request should try again.
		return flightResult{}, fmt.Errorf("redirect: look up %q: %w", code, err)
	}

	if useRemote {
		ttl := r.cfg.TTLs.Remote
		if !l.Found {
			ttl = r.cfg.TTLs.RemoteMiss
		}
		rctx, cancel := context.WithTimeout(ctx, r.cfg.RemoteTimeout)
		if err := r.cfg.Remote.Set(rctx, code, l, jitter(ttl)); err != nil {
			r.remoteFailed("redis set failed", err)
		}
		cancel()
	}
	r.remember(code, l)
	return flightResult{l, SourcePostgres}, nil
}

func (r *Resolver) remember(code string, l Lookup) {
	if r.cfg.Memory == nil {
		return
	}
	ttl := r.cfg.TTLs.Memory
	if !l.Found {
		ttl = r.cfg.TTLs.MemoryMiss
	}
	r.cfg.Memory.Set(code, l, ttl)
}

// Forget drops code from this process's memory cache, so the next request
// asks Redis or Postgres again.
func (r *Resolver) Forget(code string) {
	if r.cfg.Memory != nil {
		r.cfg.Memory.Delete(code)
	}
}

// remoteUp reports whether to try Redis: it is configured, and has not
// failed within the last RemoteBackoff.
func (r *Resolver) remoteUp() bool {
	return r.cfg.Remote != nil && r.cfg.Now().UnixNano() >= r.remoteDownUntil.Load()
}

func (r *Resolver) remoteFailed(msg string, err error) {
	now := r.cfg.Now()
	r.remoteDownUntil.Store(now.Add(r.cfg.RemoteBackoff).UnixNano())
	r.warnRemote(now, msg, err)
}

func (r *Resolver) warnRemote(at time.Time, msg string, err error) {
	now := at.UnixNano()
	last := r.lastRemoteWarn.Load()
	if now-last < int64(remoteWarnEvery) || !r.lastRemoteWarn.CompareAndSwap(last, now) {
		return
	}
	r.cfg.Log.Warn(msg, "err", err, "next_warning_in", remoteWarnEvery)
}

// jitter spreads ttl by up to 10% either way, so entries cached in the
// same second do not all expire in the same second and send a burst of
// lookups to Postgres together.
func jitter(ttl time.Duration) time.Duration {
	return ttl + time.Duration((rand.Float64()*0.2-0.1)*float64(ttl))
}
