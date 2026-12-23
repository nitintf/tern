// Package cache is a small in-process cache: a fixed number of entries,
// each with its own time to live, least recently used out first.
//
// It is the first place the redirect service looks, before Redis and
// Postgres. A hit costs a map lookup and a mutex, with no network at all.
//
// The cache is split into shards, each with its own lock, so goroutines
// serving different codes rarely wait on each other. A key always lands in
// the same shard (by its hash), and each shard evicts on its own, so the
// cache as a whole is close to LRU, not exactly LRU. That trade is normal
// for a cache under heavy concurrency.
package cache

import (
	"container/list"
	"hash/maphash"
	"sync"
	"time"
)

// shardCount is a power of two, so picking a shard is a bit mask.
const shardCount = 64

// LRU maps string keys to values of type V. It is safe for concurrent use.
// The zero value is not usable; call New.
type LRU[V any] struct {
	shards [shardCount]shard[V]
	seed   maphash.Seed
	now    func() time.Time
}

type shard[V any] struct {
	mu    sync.Mutex
	items map[string]*list.Element // key to its element in order
	order *list.List               // front is the most recently used
	max   int
}

type entry[V any] struct {
	key     string
	value   V
	expires time.Time
}

// New returns a cache that holds about size entries: size is split evenly
// across the shards, rounded up. size must be greater than 0.
func New[V any](size int) *LRU[V] {
	return newWithClock[V](size, time.Now)
}

// newWithClock lets tests move time forward without sleeping.
func newWithClock[V any](size int, now func() time.Time) *LRU[V] {
	if size <= 0 {
		panic("cache: size must be greater than 0")
	}
	perShard := (size + shardCount - 1) / shardCount
	c := &LRU[V]{seed: maphash.MakeSeed(), now: now}
	for i := range c.shards {
		c.shards[i] = shard[V]{items: make(map[string]*list.Element), order: list.New(), max: perShard}
	}
	return c
}

func (c *LRU[V]) shard(key string) *shard[V] {
	return &c.shards[maphash.String(c.seed, key)&(shardCount-1)]
}

// Get returns the value for key, if it is there and has not expired.
func (c *LRU[V]) Get(key string) (V, bool) {
	s := c.shard(key)
	s.mu.Lock()
	defer s.mu.Unlock()

	el, ok := s.items[key]
	if !ok {
		var zero V
		return zero, false
	}
	e := el.Value.(*entry[V])
	if !c.now().Before(e.expires) {
		// Expired: drop it now rather than wait to be evicted.
		s.order.Remove(el)
		delete(s.items, key)
		var zero V
		return zero, false
	}
	s.order.MoveToFront(el)
	return e.value, true
}

// Set stores value under key for ttl, replacing any value already there.
// When the key's shard is full, its least recently used entry goes. A ttl
// of 0 or less stores nothing.
func (c *LRU[V]) Set(key string, value V, ttl time.Duration) {
	if ttl <= 0 {
		return
	}
	expires := c.now().Add(ttl)
	s := c.shard(key)
	s.mu.Lock()
	defer s.mu.Unlock()

	if el, ok := s.items[key]; ok {
		e := el.Value.(*entry[V])
		e.value, e.expires = value, expires
		s.order.MoveToFront(el)
		return
	}
	if s.order.Len() >= s.max {
		oldest := s.order.Back()
		s.order.Remove(oldest)
		delete(s.items, oldest.Value.(*entry[V]).key)
	}
	s.items[key] = s.order.PushFront(&entry[V]{key: key, value: value, expires: expires})
}

// Delete removes key, if it is there.
func (c *LRU[V]) Delete(key string) {
	s := c.shard(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	if el, ok := s.items[key]; ok {
		s.order.Remove(el)
		delete(s.items, key)
	}
}

// Len returns how many entries are stored, expired ones not yet dropped
// included.
func (c *LRU[V]) Len() int {
	n := 0
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		n += s.order.Len()
		s.mu.Unlock()
	}
	return n
}
