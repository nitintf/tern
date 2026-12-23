package cache

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// clock is a time the test moves by hand.
type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newTestCache(size int) (*LRU[string], *clock) {
	clk := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	return newWithClock[string](size, clk.now), clk
}

// sameShard returns n keys that hash to one shard, so a test can fill
// that shard and watch what it evicts.
func sameShard(c *LRU[string], n int) []string {
	want := c.shard("k0")
	keys := []string{"k0"}
	for i := 1; len(keys) < n; i++ {
		k := fmt.Sprintf("k%d", i)
		if c.shard(k) == want {
			keys = append(keys, k)
		}
	}
	return keys
}

func TestGetSet(t *testing.T) {
	c, _ := newTestCache(100)
	if _, ok := c.Get("a"); ok {
		t.Fatal("empty cache returned a value")
	}
	c.Set("a", "1", time.Minute)
	c.Set("a", "2", time.Minute) // replaces
	if v, ok := c.Get("a"); !ok || v != "2" {
		t.Fatalf("Get(a) = %q, %v; want 2, true", v, ok)
	}
	c.Delete("a")
	if _, ok := c.Get("a"); ok {
		t.Fatal("deleted key still there")
	}
	c.Set("b", "1", 0)
	if c.Len() != 0 {
		t.Fatalf("a zero TTL stored an entry: Len = %d", c.Len())
	}
}

func TestExpiry(t *testing.T) {
	c, clk := newTestCache(100)
	c.Set("a", "1", 10*time.Second)
	clk.add(9 * time.Second)
	if _, ok := c.Get("a"); !ok {
		t.Fatal("expired too early")
	}
	clk.add(time.Second)
	if _, ok := c.Get("a"); ok {
		t.Fatal("still there at its expiry time")
	}
	if c.Len() != 0 {
		t.Fatalf("expired entry not dropped: Len = %d", c.Len())
	}
}

func TestEvictsLeastRecentlyUsed(t *testing.T) {
	// 2 entries per shard.
	c, _ := newTestCache(2 * shardCount)
	k := sameShard(c, 3)

	c.Set(k[0], "0", time.Minute)
	c.Set(k[1], "1", time.Minute)
	c.Get(k[0])                   // k[1] is now the least recently used
	c.Set(k[2], "2", time.Minute) // shard full: k[1] goes

	if _, ok := c.Get(k[1]); ok {
		t.Error("least recently used key was kept")
	}
	for _, key := range []string{k[0], k[2]} {
		if _, ok := c.Get(key); !ok {
			t.Errorf("%s was evicted", key)
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	c := New[int](1000)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 2000 {
				key := fmt.Sprintf("k%d", (g*i)%3000)
				c.Set(key, i, time.Minute)
				c.Get(key)
				if i%10 == 0 {
					c.Delete(key)
				}
			}
		})
	}
	wg.Wait()
	// Each shard holds at most ceil(1000/64) = 16 entries.
	if n := c.Len(); n > 16*shardCount {
		t.Fatalf("Len = %d, more than the shards can hold", n)
	}
}

func BenchmarkGetParallel(b *testing.B) {
	c := New[string](100_000)
	keys := make([]string, 10_000)
	for i := range keys {
		keys[i] = fmt.Sprintf("code%05d", i)
		c.Set(keys[i], "https://example.com/", time.Hour)
	}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			c.Get(keys[i%len(keys)])
			i++
		}
	})
}
