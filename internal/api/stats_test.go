package api

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/nitintf/tern/internal/analytics"
	"github.com/nitintf/tern/internal/link"
)

// fakeStats records the scopes it is asked for.
type fakeStats struct {
	mu     sync.Mutex
	scopes []analytics.Scope
}

func (f *fakeStats) Stats(_ context.Context, s analytics.Scope) (analytics.Stats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scopes = append(f.scopes, s)
	return analytics.Stats{Total: 5, Daily: []analytics.Day{}}, nil
}

func (f *fakeStats) last() analytics.Scope {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.scopes[len(f.scopes)-1]
}

func TestStats(t *testing.T) {
	s := newTestServer(t)
	s.store.links["mine123"] = link.Link{ID: 77, Code: "mine123", OwnerID: 1}
	s.store.links["theirs1"] = link.Link{ID: 78, Code: "theirs1", OwnerID: 2}

	if rr := s.do(t, "GET", "/stats?days=7", ""); rr.Code != http.StatusOK {
		t.Fatalf("GET /stats = %d: %s", rr.Code, rr.Body)
	}
	if got := s.stats.last(); got != (analytics.Scope{OwnerID: 1, Days: 7}) {
		t.Errorf("scope = %+v", got)
	}

	rr := s.do(t, "GET", "/links/mine123/stats", "")
	if rr.Code != http.StatusOK || decode[analytics.Stats](t, rr).Total != 5 {
		t.Fatalf("GET /links/mine123/stats = %d: %s", rr.Code, rr.Body)
	}
	if got := s.stats.last(); got != (analytics.Scope{OwnerID: 1, LinkID: 77, Days: 30}) {
		t.Errorf("scope = %+v, want link 77 over the default 30 days", got)
	}

	for _, tt := range []struct {
		path   string
		status int
	}{
		{"/links/theirs1/stats", http.StatusNotFound}, // someone else's: hidden
		{"/links/nope123/stats", http.StatusNotFound},
		{"/stats?days=0", http.StatusBadRequest},
		{"/stats?days=366", http.StatusBadRequest},
		{"/stats?days=week", http.StatusBadRequest},
	} {
		if rr := s.do(t, "GET", tt.path, ""); rr.Code != tt.status {
			t.Errorf("GET %s = %d, want %d", tt.path, rr.Code, tt.status)
		}
	}
	if rr := s.doAs(t, 0, "GET", "/stats", ""); rr.Code != http.StatusUnauthorized {
		t.Errorf("logged out: GET /stats = %d, want 401", rr.Code)
	}
}

func TestNoStatsWithoutClickHouse(t *testing.T) {
	public, _ := url.Parse("https://tern.example")
	h := New(Deps{Store: newFakeStore(), PublicURL: public, Sessions: fakeSessions})
	r := chi.NewRouter()
	h.Mount(r)
	for _, path := range []string{"/stats", "/links/abc1234/stats"} {
		if r.Match(chi.NewRouteContext(), "GET", path) {
			t.Errorf("%s is routed without a stats reader", path)
		}
	}
}
