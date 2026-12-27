// Package safety checks destination URLs against Google Safe Browsing.
//
// The API checks a URL when a link is created and refuses known-bad ones.
// The worker checks every active link again once a day, because a URL
// that was safe when it was shortened can be hacked or repurposed later,
// and blocks the ones that turn bad.
//
// It uses the Safe Browsing Lookup API (v4): one HTTPS request per batch
// of up to 500 URLs, answered with only the URLs that matched a list.
// https://developers.google.com/safe-browsing/v4/lookup-api
package safety

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nitintf/tern/internal/link"
)

// MaxURLs is how many URLs one Lookup API request may carry.
const MaxURLs = 500

// DefaultEndpoint is the Lookup API's address.
const DefaultEndpoint = "https://safebrowsing.googleapis.com/v4/threatMatches:find"

// Checker reports which of a set of URLs are unsafe. *SafeBrowsing
// implements it.
type Checker interface {
	// Check returns the unsafe URLs among urls, each with the reason to
	// block it. Safe URLs are not in the map.
	Check(ctx context.Context, urls []string) (map[string]link.Reason, error)
}

// SafeBrowsing is a Lookup API client.
type SafeBrowsing struct {
	key      string
	endpoint string
	http     *http.Client
}

// Option changes a SafeBrowsing client. Tests use them.
type Option func(*SafeBrowsing)

// WithEndpoint sends requests to u instead of Google.
func WithEndpoint(u string) Option { return func(s *SafeBrowsing) { s.endpoint = u } }

// WithHTTPClient sets the HTTP client.
func WithHTTPClient(c *http.Client) Option { return func(s *SafeBrowsing) { s.http = c } }

// NewSafeBrowsing returns a client that authenticates with the API key.
func NewSafeBrowsing(key string, opts ...Option) *SafeBrowsing {
	s := &SafeBrowsing{
		key:      key,
		endpoint: DefaultEndpoint,
		http:     &http.Client{Timeout: 10 * time.Second},
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// threatTypes are the lists Tern blocks for, each with its reason.
var threatTypes = map[string]link.Reason{
	"MALWARE":                         link.ReasonMalware,
	"POTENTIALLY_HARMFUL_APPLICATION": link.ReasonMalware,
	"SOCIAL_ENGINEERING":              link.ReasonPhishing,
	"UNWANTED_SOFTWARE":               link.ReasonUnwanted,
}

// rank orders reasons for a URL on several lists: the worst one wins.
var rank = map[link.Reason]int{link.ReasonPhishing: 3, link.ReasonMalware: 2, link.ReasonUnwanted: 1}

type (
	entry struct {
		URL string `json:"url"`
	}
	request struct {
		Client struct {
			ClientID      string `json:"clientId"`
			ClientVersion string `json:"clientVersion"`
		} `json:"client"`
		ThreatInfo struct {
			ThreatTypes      []string `json:"threatTypes"`
			PlatformTypes    []string `json:"platformTypes"`
			ThreatEntryTypes []string `json:"threatEntryTypes"`
			ThreatEntries    []entry  `json:"threatEntries"`
		} `json:"threatInfo"`
	}
	response struct {
		Matches []struct {
			ThreatType string `json:"threatType"`
			Threat     entry  `json:"threat"`
		} `json:"matches"`
	}
)

// Check looks urls up, in requests of up to MaxURLs each.
func (s *SafeBrowsing) Check(ctx context.Context, urls []string) (map[string]link.Reason, error) {
	unsafe := map[string]link.Reason{}
	for start := 0; start < len(urls); start += MaxURLs {
		end := min(start+MaxURLs, len(urls))
		if err := s.check(ctx, urls[start:end], unsafe); err != nil {
			return nil, err
		}
	}
	return unsafe, nil
}

func (s *SafeBrowsing) check(ctx context.Context, urls []string, unsafe map[string]link.Reason) error {
	var req request
	req.Client.ClientID, req.Client.ClientVersion = "tern", "1"
	for t := range threatTypes {
		req.ThreatInfo.ThreatTypes = append(req.ThreatInfo.ThreatTypes, t)
	}
	req.ThreatInfo.PlatformTypes = []string{"ANY_PLATFORM"}
	req.ThreatInfo.ThreatEntryTypes = []string{"URL"}
	for _, u := range urls {
		req.ThreatInfo.ThreatEntries = append(req.ThreatInfo.ThreatEntries, entry{URL: u})
	}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}

	r, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	// In a header, not the ?key= parameter: net/http puts the URL in its
	// errors, and those get logged.
	r.Header.Set("X-Goog-Api-Key", s.key)
	resp, err := s.http.Do(r)
	if err != nil {
		return fmt.Errorf("safe browsing: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("safe browsing: %s: %s", resp.Status, bytes.TrimSpace(msg))
	}

	var out response
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return fmt.Errorf("safe browsing: decoding the response: %w", err)
	}
	for _, m := range out.Matches {
		reason, ok := threatTypes[m.ThreatType]
		if !ok {
			continue
		}
		if rank[reason] > rank[unsafe[m.Threat.URL]] {
			unsafe[m.Threat.URL] = reason
		}
	}
	return nil
}

// Worst returns the most serious reason in unsafe, as Check returns it,
// and one URL that has it. The URL is empty when unsafe is.
func Worst(unsafe map[string]link.Reason) (link.Reason, string) {
	var reason link.Reason
	var worst string
	for u, r := range unsafe {
		if worst == "" || rank[r] > rank[reason] || (rank[r] == rank[reason] && u < worst) {
			reason, worst = r, u
		}
	}
	return reason, worst
}
