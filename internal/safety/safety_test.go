package safety

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nitintf/tern/internal/link"
)

// fakeGoogle answers like the Lookup API, listing the URLs in bad. It
// records how many URLs each request carried.
func fakeGoogle(t *testing.T, bad map[string][]string) (*SafeBrowsing, *[]int) {
	t.Helper()
	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "test-key" || r.URL.Query().Get("key") != "" {
			http.Error(w, "bad key", http.StatusForbidden)
			return
		}
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		sizes = append(sizes, len(req.ThreatInfo.ThreatEntries))
		var out response
		for _, e := range req.ThreatInfo.ThreatEntries {
			for _, tt := range bad[e.URL] {
				out.Matches = append(out.Matches, struct {
					ThreatType string `json:"threatType"`
					Threat     entry  `json:"threat"`
				}{tt, e})
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return NewSafeBrowsing("test-key", WithEndpoint(srv.URL)), &sizes
}

func TestCheck(t *testing.T) {
	sb, sizes := fakeGoogle(t, map[string][]string{
		"https://phish.example/login": {"SOCIAL_ENGINEERING"},
		"https://both.example/":       {"UNWANTED_SOFTWARE", "SOCIAL_ENGINEERING"},
		"https://apk.example/x.apk":   {"POTENTIALLY_HARMFUL_APPLICATION"},
	})
	urls := []string{"https://ok.example/", "https://phish.example/login", "https://both.example/", "https://apk.example/x.apk"}
	for i := range 600 { // more than one request's worth
		urls = append(urls, "https://ok.example/"+strings.Repeat("a", i%7)+string(rune('a'+i%26)))
	}

	got, err := sb.Check(context.Background(), urls)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]link.Reason{
		"https://phish.example/login": link.ReasonPhishing,
		"https://both.example/":       link.ReasonPhishing, // the worst list wins
		"https://apk.example/x.apk":   link.ReasonMalware,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for u, r := range want {
		if got[u] != r {
			t.Errorf("%s: got %q, want %q", u, got[u], r)
		}
	}
	if !slices.Equal(*sizes, []int{500, 104}) {
		t.Errorf("request sizes %v, want [500 104]", *sizes)
	}
}

func TestCheckError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "quota exceeded", http.StatusTooManyRequests)
	}))
	defer srv.Close()
	_, err := NewSafeBrowsing("secret-key", WithEndpoint(srv.URL)).Check(context.Background(), []string{"https://a.example/"})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("got %v, want a 429 error", err)
	}
	if strings.Contains(err.Error(), "secret-key") {
		t.Errorf("error %q contains the API key", err)
	}
}

type fakeStore struct {
	due     []link.Link
	checked []uint64
	forgot  []uint64
	blocked map[string]link.Reason
}

func (s *fakeStore) LinksToCheck(_ context.Context, _ time.Time, limit int) ([]link.Link, error) {
	return s.due[:min(limit, len(s.due))], nil
}

func (s *fakeStore) MarkLinksChecked(_ context.Context, ids []uint64, _ time.Time) error {
	s.checked = append(s.checked, ids...)
	return nil
}

func (s *fakeStore) ForgetLinkChecks(_ context.Context, ids []uint64) error {
	s.forgot = append(s.forgot, ids...)
	return nil
}

func (s *fakeStore) BlockLink(_ context.Context, code string, r link.Reason, _ time.Time) (link.Link, error) {
	if s.blocked == nil {
		s.blocked = map[string]link.Reason{}
	}
	s.blocked[code] = r
	return link.Link{Code: code}, nil
}

type checkerFunc func([]string) (map[string]link.Reason, error)

func (f checkerFunc) Check(_ context.Context, urls []string) (map[string]link.Reason, error) {
	return f(urls)
}

func TestRescan(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	st := &fakeStore{due: []link.Link{
		{ID: 1, Code: "safe", URL: "https://ok.example/"},
		{ID: 2, Code: "phish", URL: "https://phish.example/"},
		{ID: 3, Code: "gone", URL: "https://old.example/", ExpiresAt: &past},
	}}
	var asked []string
	r := &Rescanner{
		Store: st,
		Checker: checkerFunc(func(urls []string) (map[string]link.Reason, error) {
			asked = urls
			return map[string]link.Reason{"https://phish.example/": link.ReasonPhishing}, nil
		}),
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		RecheckAfter: 24 * time.Hour,
		Now:          func() time.Time { return now },
	}
	if err := r.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 {
		t.Errorf("checked %v; the expired link should not be", asked)
	}
	if st.blocked["phish"] != link.ReasonPhishing || len(st.blocked) != 1 {
		t.Errorf("blocked %v, want phish only", st.blocked)
	}
	if !slices.Equal(st.checked, []uint64{1}) || !slices.Equal(st.forgot, []uint64{3}) {
		t.Errorf("checked %v forgot %v, want [1] and [3]", st.checked, st.forgot)
	}
}

func TestRescanKeepsLinksDueWhenGoogleFails(t *testing.T) {
	st := &fakeStore{due: []link.Link{{ID: 1, Code: "a", URL: "https://a.example/"}}}
	r := &Rescanner{
		Store:   st,
		Checker: checkerFunc(func([]string) (map[string]link.Reason, error) { return nil, errors.New("down") }),
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	if err := r.RunOnce(context.Background()); err == nil {
		t.Fatal("want the error, so the job logs it")
	}
	if len(st.checked) != 0 {
		t.Errorf("marked %v checked; they should be tried again next run", st.checked)
	}
}
