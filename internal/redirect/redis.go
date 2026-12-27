package redirect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/nitintf/tern/internal/link"
)

// CacheKey is the Redis key a code's Lookup is stored under. The version
// is part of the key, so a change to the stored format starts from empty
// keys instead of misreading old ones. The worker deletes these keys when
// a link changes.
func CacheKey(code string) string { return "tern:link:v2:" + code }

// InvalidateChannel is the Redis pub/sub channel the worker publishes a
// code on when its link changes. Every redirect instance listens and drops
// the code from its memory cache (Listen).
const InvalidateChannel = "tern:link:invalidate"

// Subscriber is the part of a Redis client Listen needs.
// *redis.ClusterClient has it.
type Subscriber interface {
	Subscribe(ctx context.Context, channels ...string) *redis.PubSub
}

// Listen drops each code published on InvalidateChannel from r's memory
// cache, until ctx is cancelled. The client resubscribes by itself after
// a disconnect; codes published while it was away are missed, and their
// memory entries expire on their own within TTLs.Memory.
func Listen(ctx context.Context, sub Subscriber, r *Resolver) {
	ps := sub.Subscribe(ctx, InvalidateChannel)
	defer func() { _ = ps.Close() }()
	ch := ps.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			r.Forget(msg.Payload)
		}
	}
}

// RedisCache stores Lookups in Redis. Use it as ResolverConfig.Remote.
type RedisCache struct {
	client redis.Cmdable
}

// NewRedisCache returns a RedisCache that uses client, such as a
// *redis.ClusterClient from redisx.NewCluster.
func NewRedisCache(client redis.Cmdable) *RedisCache {
	return &RedisCache{client: client}
}

// stored is a Lookup as JSON, with short names: the value is written for
// every cached link, so bytes add up.
type stored struct {
	Missing  bool   `json:"m,omitempty"`
	URL      string `json:"u,omitempty"`
	Expires  int64  `json:"e,omitempty"` // Unix milliseconds; 0 means never
	Disabled bool   `json:"d,omitempty"`
	Blocked  bool   `json:"b,omitempty"`
	// Targets, in link.Targets's JSON. Nil when there are none.
	Targets *link.Targets `json:"t,omitempty"`
	LinkID  uint64        `json:"i,omitempty"`
	OwnerID int64         `json:"o,omitempty"`
}

func encode(l Lookup) ([]byte, error) {
	s := stored{Missing: !l.Found, URL: l.URL, Disabled: l.Disabled, Blocked: l.Blocked, LinkID: l.LinkID, OwnerID: l.OwnerID}
	if !l.ExpiresAt.IsZero() {
		s.Expires = l.ExpiresAt.UnixMilli()
	}
	if !l.Targets.IsZero() {
		s.Targets = &l.Targets
	}
	return json.Marshal(s)
}

func decode(b []byte) (Lookup, error) {
	var s stored
	if err := json.Unmarshal(b, &s); err != nil {
		return Lookup{}, err
	}
	l := Lookup{Found: !s.Missing, URL: s.URL, Disabled: s.Disabled, Blocked: s.Blocked, LinkID: s.LinkID, OwnerID: s.OwnerID}
	if s.Targets != nil {
		l.Targets = *s.Targets
	}
	if s.Expires != 0 {
		l.ExpiresAt = time.UnixMilli(s.Expires).UTC()
	}
	if l.Found && l.URL == "" {
		return Lookup{}, errors.New("found link without a URL")
	}
	return l, nil
}

// Get implements Remote.
func (c *RedisCache) Get(ctx context.Context, code string) (Lookup, bool, error) {
	b, err := c.client.Get(ctx, CacheKey(code)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Lookup{}, false, nil
	}
	if err != nil {
		return Lookup{}, false, fmt.Errorf("redis get: %w", err)
	}
	l, err := decode(b)
	if err != nil {
		// A value we cannot read is a miss: Postgres has the answer, and
		// the Set that follows overwrites the bad value.
		return Lookup{}, false, nil
	}
	return l, true, nil
}

// Set implements Remote.
func (c *RedisCache) Set(ctx context.Context, code string, l Lookup, ttl time.Duration) error {
	b, err := encode(l)
	if err != nil {
		return err
	}
	if err := c.client.Set(ctx, CacheKey(code), b, ttl).Err(); err != nil {
		return fmt.Errorf("redis set: %w", err)
	}
	return nil
}
