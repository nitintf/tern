package purge

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/nitintf/tern/internal/events"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/redirect"
)

type fakeRedis struct {
	mu        sync.Mutex
	deleted   []string
	published []string
	err       error
}

func (f *fakeRedis) Del(ctx context.Context, keys ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := redis.NewIntCmd(ctx)
	if f.err != nil {
		cmd.SetErr(f.err)
		return cmd
	}
	f.deleted = append(f.deleted, keys...)
	return cmd
}

func (f *fakeRedis) Publish(ctx context.Context, channel string, message any) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := redis.NewIntCmd(ctx)
	if channel == redirect.InvalidateChannel {
		f.published = append(f.published, message.(string))
	}
	return cmd
}

func (f *fakeRedis) snapshot() (del, pub []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deleted...), append([]string(nil), f.published...)
}

// edge records the PURGE requests it gets.
type edge struct {
	mu     sync.Mutex
	purged []string
	srv    *httptest.Server
}

func newEdge(t *testing.T) *edge {
	e := &edge{}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PURGE" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		e.mu.Lock()
		e.purged = append(e.purged, r.URL.Path)
		e.mu.Unlock()
	}))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *edge) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.purged)
}

// recorder returns a function that wraps an encoded event in a record,
// failing t if encoding failed.
func recorder(t *testing.T) func([]byte, error) *kgo.Record {
	return func(b []byte, err error) *kgo.Record {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return &kgo.Record{Value: b}
	}
}

func TestHandlePurgesEveryLayerTwice(t *testing.T) {
	record := recorder(t)
	rdb := &fakeRedis{}
	e1, e2 := newEdge(t), newEdge(t)
	p := New(Config{Redis: rdb, Edges: []string{e1.srv.URL, e2.srv.URL + "/"}, Again: 20 * time.Millisecond})

	l := link.Link{ID: 1, Code: "abc1234", URL: "https://example.com/", CreatedAt: time.Now()}
	disabled := l
	disabled.Disable(time.Now(), link.ReasonOwner)
	recs := []*kgo.Record{
		record(events.LinkCreated(l)),
		record(events.LinkDisabled(disabled)), // same code: purged once per pass
		{Value: []byte("not protobuf at all \xff")},
	}
	if err := p.Handle(context.Background(), recs); err != nil {
		t.Fatal(err)
	}

	del, pub := rdb.snapshot()
	if len(del) != 1 || del[0] != redirect.CacheKey("abc1234") {
		t.Errorf("deleted %v, want [%s]", del, redirect.CacheKey("abc1234"))
	}
	if len(pub) != 1 || pub[0] != "abc1234" {
		t.Errorf("published %v, want [abc1234]", pub)
	}
	if e1.count() != 1 || e2.count() != 1 || e1.purged[0] != "/abc1234" {
		t.Errorf("edges purged %v and %v, want /abc1234 once each", e1.purged, e2.purged)
	}

	// The second purge, for a row the lagging replica put back.
	deadline := time.Now().Add(2 * time.Second)
	for e1.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if del, _ := rdb.snapshot(); len(del) != 2 || e1.count() != 2 || e2.count() != 2 {
		t.Errorf("second purge: %d deletes, edges %d and %d; want 2 each", len(del), e1.count(), e2.count())
	}
}

func TestHandleRetriesWhenRedisFails(t *testing.T) {
	record := recorder(t)
	p := New(Config{Redis: &fakeRedis{err: errors.New("cluster down")}})
	l := link.Link{ID: 1, Code: "abc1234", URL: "https://example.com/", CreatedAt: time.Now()}
	if err := p.Handle(context.Background(), []*kgo.Record{record(events.LinkCreated(l))}); err == nil {
		t.Fatal("a Redis failure was not returned, so the batch would be committed")
	}
}

func TestEdgeFailureIsNotFatal(t *testing.T) {
	rdb := &fakeRedis{}
	p := New(Config{Redis: rdb, Edges: []string{"http://127.0.0.1:1"}})
	if err := p.Purge(context.Background(), []string{"abc1234"}); err != nil {
		t.Fatalf("an unreachable edge failed the purge: %v", err)
	}
	if del, _ := rdb.snapshot(); len(del) != 1 {
		t.Error("redis was not purged")
	}
}
