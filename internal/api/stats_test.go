package api

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/nitintf/tern/internal/analytics"
	"github.com/nitintf/tern/internal/link"
)

// fakeStats records the queries it is asked for.
type fakeStats struct {
	mu      sync.Mutex
	queries []analytics.Query
}

func (f *fakeStats) Stats(_ context.Context, q analytics.Query) (analytics.Stats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	return analytics.Stats{Totals: analytics.Totals{Clicks: 5}}, nil
}

func (f *fakeStats) last() analytics.Query {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.queries[len(f.queries)-1]
}

func TestStats(t *testing.T) {
	s := newTestServer(t)
	s.store.links["mine123"] = link.Link{ID: 77, Code: "mine123", OwnerID: 1}
	s.store.links["theirs1"] = link.Link{ID: 78, Code: "theirs1", OwnerID: 2}

	rr := s.do(t, "GET", "/stats?interval=24h&tz=Asia/Kolkata&country=IN&referrer=(none)&link=mine123&limit=100", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /stats = %d: %s", rr.Code, rr.Body)
	}
	got := s.stats.last()
	if got.OwnerID != 1 || got.LinkID != 0 || got.Interval != analytics.Last24Hours || got.Limit != 100 ||
		got.Location.String() != "Asia/Kolkata" {
		t.Errorf("query = %+v", got)
	}
	want := map[analytics.Dimension]string{analytics.DimCountry: "IN", analytics.DimReferrer: analytics.None, analytics.DimLink: "mine123"}
	if !maps.Equal(got.Filters, want) {
		t.Errorf("filters = %v, want %v", got.Filters, want)
	}

	// The old ?days= still works.
	if rr := s.do(t, "GET", "/stats?days=7", ""); rr.Code != http.StatusOK || s.stats.last().Interval != analytics.Last7Days {
		t.Errorf("days=7: %d, %+v", rr.Code, s.stats.last())
	}

	rr = s.do(t, "GET", "/links/mine123/stats?link=other", "")
	if rr.Code != http.StatusOK || decode[analytics.Stats](t, rr).Clicks != 5 {
		t.Fatalf("GET /links/mine123/stats = %d: %s", rr.Code, rr.Body)
	}
	if got := s.stats.last(); got.LinkID != 77 || got.Interval != analytics.Last30Days || len(got.Filters) != 0 {
		t.Errorf("query = %+v, want link 77 over 30 days and no link filter", got)
	}

	for _, tt := range []struct {
		path   string
		status int
	}{
		{"/links/theirs1/stats", http.StatusNotFound}, // someone else's: hidden
		{"/links/nope123/stats", http.StatusNotFound},
		{"/stats?days=0", http.StatusBadRequest},
		{"/stats?days=366", http.StatusBadRequest},
		{"/stats?interval=week", http.StatusBadRequest},
		{"/stats?tz=Mars/Base", http.StatusBadRequest},
		{"/stats?tz=Local", http.StatusBadRequest},
		{"/stats?limit=101", http.StatusBadRequest},
		{"/stats?country=", http.StatusBadRequest},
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
