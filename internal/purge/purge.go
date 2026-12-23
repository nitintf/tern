// Package purge removes a link from every cache when it changes, so a
// disabled link stops redirecting within seconds instead of when cached
// copies expire.
//
// The worker reads link events from Kafka (tern.link, published through
// the outbox) and, for each code:
//
//  1. deletes its Redis entry,
//  2. publishes it on redirect.InvalidateChannel, so every redirect
//     instance drops it from memory,
//  3. sends PURGE /{code} to every CDN edge.
//
// Created links are purged too: the code may be cached as "not found"
// from a request made before it existed.
//
// Each purge runs twice, the second time after a short delay. The event
// comes from the primary, but redirects read the replica, which can lag:
// a redirect that misses right after the first purge may read the old row
// from the replica and cache it again. The second purge clears that.
package purge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/nitintf/tern/internal/events/v1"
	"github.com/nitintf/tern/internal/redirect"
)

// Redis is the part of a Redis client the Purger uses.
type Redis interface {
	Del(ctx context.Context, keys ...string) *redis.IntCmd
	Publish(ctx context.Context, channel string, message any) *redis.IntCmd
}

// Config wires a Purger.
type Config struct {
	Redis Redis
	// Edges are the CDN edges' base URLs, such as http://localhost:6081.
	// Each gets PURGE /{code}. Locally Varnish; in production this is
	// where a Cloudflare purge would go.
	Edges []string
	// Again is how long to wait before the second purge. 0 means 5s.
	Again time.Duration
	HTTP  *http.Client
	Log   *slog.Logger
}

// Purger handles link events.
type Purger struct {
	cfg Config
}

// New returns a Purger.
func New(cfg Config) *Purger {
	if cfg.Again <= 0 {
		cfg.Again = 5 * time.Second
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{
			Timeout: 3 * time.Second,
			// Varnish closes idle connections after 5s; drop ours first.
			Transport: &http.Transport{IdleConnTimeout: 4 * time.Second, MaxIdleConnsPerHost: 4},
		}
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Purger{cfg: cfg}
}

// Handle purges the codes in a batch of tern.link records. It is a
// kafkax.Handler: an error (Redis unreachable) makes the batch run again.
func (p *Purger) Handle(ctx context.Context, records []*kgo.Record) error {
	codes := make([]string, 0, len(records))
	seen := make(map[string]bool, len(records))
	for _, rec := range records {
		code, kind, err := decode(rec.Value)
		if err != nil {
			// Retrying cannot fix a message that does not decode.
			p.cfg.Log.Error("link event skipped", "offset", rec.Offset, "err", err)
			continue
		}
		p.cfg.Log.Debug("link event", "code", code, "event", kind)
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	if err := p.Purge(ctx, codes); err != nil {
		return err
	}
	// Best effort, after the batch is committed: see the package comment.
	time.AfterFunc(p.cfg.Again, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := p.Purge(ctx, codes); err != nil {
			p.cfg.Log.Warn("second purge failed", "codes", len(codes), "err", err)
		}
	})
	return nil
}

// Purge removes codes from Redis, every redirect instance's memory and
// every edge. Only a Redis failure is an error: edges cache for a minute
// at most, so an edge that cannot be reached is logged, not retried
// forever.
func (p *Purger) Purge(ctx context.Context, codes []string) error {
	keys := make([]string, len(codes))
	for i, c := range codes {
		keys[i] = redirect.CacheKey(c)
	}
	// One DEL per key: in a cluster, keys in one command must share a
	// slot, and these are spread across the cluster.
	for _, k := range keys {
		if err := p.cfg.Redis.Del(ctx, k).Err(); err != nil {
			return fmt.Errorf("purge: redis del: %w", err)
		}
	}
	for _, c := range codes {
		if err := p.cfg.Redis.Publish(ctx, redirect.InvalidateChannel, c).Err(); err != nil {
			return fmt.Errorf("purge: redis publish: %w", err)
		}
	}
	var errs []error
	for _, edge := range p.cfg.Edges {
		for _, c := range codes {
			if err := p.purgeEdge(ctx, edge, c); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if len(errs) > 0 {
		p.cfg.Log.Warn("edge purge failed; edges serve the old answer until it expires", "err", errors.Join(errs...))
	}
	return nil
}

func (p *Purger) purgeEdge(ctx context.Context, edge, code string) error {
	u := strings.TrimRight(edge, "/") + "/" + url.PathEscape(code)
	req, err := http.NewRequestWithContext(ctx, "PURGE", u, nil)
	if err != nil {
		return err
	}
	// PURGE is safe to repeat. Saying so (a nil Idempotency-Key, which is
	// not sent) lets net/http retry it when a pooled connection turns out
	// to be closed, as it does for GET.
	req.Header["Idempotency-Key"] = nil
	resp, err := p.cfg.HTTP.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("PURGE %s: %s", u, resp.Status)
	}
	return nil
}

func decode(b []byte) (code, kind string, err error) {
	var ev eventsv1.LinkEvent
	if err := proto.Unmarshal(b, &ev); err != nil {
		return "", "", fmt.Errorf("decode link event: %w", err)
	}
	var l *eventsv1.Link
	switch e := ev.GetEvent().(type) {
	case *eventsv1.LinkEvent_Created:
		l, kind = e.Created.GetLink(), "created"
	case *eventsv1.LinkEvent_Disabled:
		l, kind = e.Disabled.GetLink(), "disabled"
	default:
		return "", "", errors.New("link event of an unknown kind")
	}
	if l.GetCode() == "" {
		return "", "", errors.New("link event without a code")
	}
	return l.GetCode(), kind, nil
}
