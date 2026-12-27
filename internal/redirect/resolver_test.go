package redirect

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nitintf/tern/internal/cache"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/store"
)

// fakeLinks is Postgres: a map of links, counting reads. If gate is set,
// each read waits for it to close.
type fakeLinks struct {
	mu    sync.Mutex
	links map[string]link.Link
	err   error
	gate  chan struct{}
	reads atomic.Int32
}

func (f *fakeLinks) GetLinkByCode(ctx context.Context, code string) (link.Link, error) {
	f.reads.Add(1)
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return link.Link{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return link.Link{}, f.err
	}
	l, ok := f.links[code]
	if !ok {
		return link.Link{}, store.ErrNotFound
	}
	return l, nil
}

// fakeRemote is Redis: a map, counting calls, failing every call if err is set.
type fakeRemote struct {
	mu         sync.Mutex
	items      map[string]Lookup
	ttls       map[string]time.Duration
	err        error
	gets, sets int
}

func newFakeRemote() *fakeRemote {
	return &fakeRemote{items: map[string]Lookup{}, ttls: map[string]time.Duration{}}
}

func (f *fakeRemote) Get(_ context.Context, code string) (Lookup, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	if f.err != nil {
		return Lookup{}, false, f.err
	}
	l, ok := f.items[code]
	return l, ok, nil
}

func (f *fakeRemote) Set(_ context.Context, code string, l Lookup, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sets++
	if f.err != nil {
		return f.err
	}
	f.items[code], f.ttls[code] = l, ttl
	return nil
}

var example = link.Link{ID: 1, Code: "abc1234", URL: "https://example.com/a"}

func newTestResolver(links *fakeLinks, remote Remote) *Resolver {
	return NewResolver(ResolverConfig{Links: links, Memory: cache.New[Lookup](1000), Remote: remote})
}

func TestResolveFillsEveryLayer(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{example.Code: example}}
	remote := newFakeRemote()
	r := newTestResolver(links, remote)
	ctx := context.Background()

	for i, want := range []Source{SourcePostgres, SourceMemory} {
		l, src, err := r.Resolve(ctx, example.Code)
		if err != nil || !l.Found || l.URL != example.URL || src != want {
			t.Fatalf("call %d: Resolve = %+v, %v, %v; want found from %v", i, l, src, err, want)
		}
	}
	if got := remote.items[example.Code]; got.URL != example.URL {
		t.Errorf("redis not filled: %+v", got)
	}
	if ttl := remote.ttls[example.Code]; ttl < 9*time.Minute || ttl > 11*time.Minute {
		t.Errorf("redis TTL = %v, want about 10m", ttl)
	}

	// Another instance, with a cold memory cache, gets it from Redis.
	other := newTestResolver(links, remote)
	if _, src, _ := other.Resolve(ctx, example.Code); src != SourceRedis {
		t.Errorf("second instance read from %v, want redis", src)
	}
	if n := links.reads.Load(); n != 1 {
		t.Errorf("postgres read %d times, want 1", n)
	}
}

func TestResolveCachesMisses(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{}}
	remote := newFakeRemote()
	r := newTestResolver(links, remote)

	for range 3 {
		l, _, err := r.Resolve(context.Background(), "nope123")
		if err != nil || l.Found {
			t.Fatalf("Resolve = %+v, %v; want not found", l, err)
		}
	}
	if n := links.reads.Load(); n != 1 {
		t.Errorf("postgres read %d times for a missing code, want 1", n)
	}
	if ttl := remote.ttls["nope123"]; ttl > 20*time.Second {
		t.Errorf("a miss is cached in redis for %v; want a short time", ttl)
	}
}

func TestResolveSharesOneLookup(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{example.Code: example}, gate: make(chan struct{})}
	r := newTestResolver(links, newFakeRemote())

	const callers = 50
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for range callers {
		wg.Go(func() {
			l, _, err := r.Resolve(context.Background(), example.Code)
			if err == nil && l.URL != example.URL {
				err = errors.New("wrong URL")
			}
			errs <- err
		})
	}
	// Let every caller reach the lookup, then let Postgres answer.
	for links.reads.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(links.gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := links.reads.Load(); n != 1 {
		t.Errorf("%d concurrent misses read postgres %d times, want 1", callers, n)
	}
}

func TestResolveSurvivesOneCallerLeaving(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{example.Code: example}, gate: make(chan struct{})}
	r := newTestResolver(links, nil)

	// The first caller starts the lookup, then gives up.
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() {
		_, _, err := r.Resolve(ctx, example.Code)
		first <- err
	}()
	for links.reads.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	second := make(chan error, 1)
	go func() {
		_, _, err := r.Resolve(context.Background(), example.Code)
		second <- err
	}()
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled caller: err = %v", err)
	}
	close(links.gate)
	if err := <-second; err != nil {
		t.Fatalf("the other caller failed with the first: %v", err)
	}
}

func TestResolveWithoutRedis(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{example.Code: example}}
	remote := newFakeRemote()
	remote.err = errors.New("connection refused")
	r := newTestResolver(links, remote)

	l, src, err := r.Resolve(context.Background(), example.Code)
	if err != nil || !l.Found || src != SourcePostgres {
		t.Fatalf("with redis down: Resolve = %+v, %v, %v; want found from postgres", l, src, err)
	}
}

func TestResolveSkipsRedisAfterFailure(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{"abc1234": example, "def5678": example}}
	remote := newFakeRemote()
	remote.err = errors.New("i/o timeout")
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	r := NewResolver(ResolverConfig{
		Links: links, Remote: remote, RemoteBackoff: time.Second,
		Now: func() time.Time { return now },
	})
	ctx := context.Background()

	// Redis fails on the first; the second skips it. Postgres answers both.
	for _, code := range []string{"abc1234", "def5678"} {
		if _, _, err := r.Resolve(ctx, code); err != nil {
			t.Fatal(err)
		}
	}
	if remote.gets != 1 || remote.sets != 0 {
		t.Fatalf("within the backoff: %d gets, %d sets; want 1 and 0", remote.gets, remote.sets)
	}

	now = now.Add(time.Second)
	remote.err = nil
	if _, _, err := r.Resolve(ctx, "def5678"); err != nil {
		t.Fatal(err)
	}
	if remote.gets != 2 || remote.sets != 1 {
		t.Fatalf("after the backoff: %d gets, %d sets; want 2 and 1", remote.gets, remote.sets)
	}
}

// slowRemote never answers before its context ends, like a dead node.
type slowRemote struct{}

func (slowRemote) Get(ctx context.Context, _ string) (Lookup, bool, error) {
	<-ctx.Done()
	return Lookup{}, false, ctx.Err()
}

func (slowRemote) Set(ctx context.Context, _ string, _ Lookup, _ time.Duration) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestResolveSlowRedisLeavesTimeForPostgres(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{example.Code: example}}
	r := NewResolver(ResolverConfig{
		Links: links, Remote: slowRemote{},
		LookupTimeout: 200 * time.Millisecond, RemoteTimeout: 20 * time.Millisecond,
	})

	start := time.Now()
	l, src, err := r.Resolve(context.Background(), example.Code)
	if err != nil || !l.Found || src != SourcePostgres {
		t.Fatalf("Resolve = %+v, %v, %v; want found from postgres", l, src, err)
	}
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Errorf("took %v; a hung Redis should cost about RemoteTimeout", d)
	}
}

func TestResolveDoesNotCacheErrors(t *testing.T) {
	links := &fakeLinks{links: map[string]link.Link{example.Code: example}, err: errors.New("replica down")}
	remote := newFakeRemote()
	r := newTestResolver(links, remote)

	if _, _, err := r.Resolve(context.Background(), example.Code); err == nil {
		t.Fatal("no error with postgres down")
	}
	if remote.sets != 0 {
		t.Error("a failed lookup was written to redis")
	}
	links.mu.Lock()
	links.err = nil
	links.mu.Unlock()
	if l, _, err := r.Resolve(context.Background(), example.Code); err != nil || !l.Found {
		t.Fatalf("after recovery: Resolve = %+v, %v", l, err)
	}
}

func TestLookupStatus(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		l    Lookup
		want link.Status
	}{
		{"active", Lookup{Found: true}, link.StatusActive},
		{"expires later", Lookup{Found: true, ExpiresAt: now.Add(time.Second)}, link.StatusActive},
		{"expires now", Lookup{Found: true, ExpiresAt: now}, link.StatusExpired},
		{"disabled and expired", Lookup{Found: true, Disabled: true, ExpiresAt: now.Add(-time.Hour)}, link.StatusDisabled},
	}
	for _, tt := range tests {
		if got := tt.l.Status(now); got != tt.want {
			t.Errorf("%s: Status = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestEncodeDecode(t *testing.T) {
	exp := time.Date(2026, 6, 1, 12, 0, 0, 123_000_000, time.UTC)
	for _, l := range []Lookup{
		{},
		{Found: true, URL: "https://example.com/"},
		{Found: true, URL: "https://example.com/", ExpiresAt: exp, Disabled: true, LinkID: 9, OwnerID: 3},
		{Found: true, URL: "https://example.com/", Disabled: true, Blocked: true},
		{Found: true, URL: "https://example.com/", Targets: link.Targets{IOS: "https://apps.apple.com/x", Geo: map[string]string{"DE": "https://example.de/"}}},
	} {
		b, err := encode(l)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decode(b)
		if err != nil || !reflect.DeepEqual(got, l) {
			t.Errorf("decode(encode(%+v)) = %+v, %v (%s)", l, got, err, b)
		}
	}
	if _, err := decode([]byte(`{}`)); err == nil {
		t.Error("a found link without a URL decoded")
	}
}
