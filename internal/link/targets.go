package link

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ErrInvalidTarget means a device or country target failed a check. The
// wrapped message says which.
var ErrInvalidTarget = errors.New("link: invalid target")

// MaxGeoTargets is how many countries one link can send elsewhere.
const MaxGeoTargets = 50

// Targets send some visitors to another URL than the link's own: people
// on iPhones to the App Store, people in Germany to the German site. The
// zero value sends everyone to the link's URL.
type Targets struct {
	IOS     string `json:"ios,omitempty"`
	Android string `json:"android,omitempty"`
	// Geo maps ISO 3166-1 alpha-2 country codes, such as "DE", to URLs.
	Geo map[string]string `json:"geo,omitempty"`
}

// IsZero reports whether t sends anyone elsewhere.
func (t Targets) IsZero() bool { return t.IOS == "" && t.Android == "" && len(t.Geo) == 0 }

// URLs returns every target URL, in a fixed order.
func (t Targets) URLs() []string {
	var out []string
	if t.IOS != "" {
		out = append(out, t.IOS)
	}
	if t.Android != "" {
		out = append(out, t.Android)
	}
	for _, cc := range slices.Sorted(maps.Keys(t.Geo)) {
		out = append(out, t.Geo[cc])
	}
	return out
}

// ParseTargets checks every URL in t with ParseURL and every country
// code, and returns t normalized: URLs as ParseURL returns them,
// country codes in upper case, and an empty Geo as nil.
func ParseTargets(t Targets, ownHosts []string) (Targets, error) {
	var out Targets
	var err error
	if t.IOS != "" {
		if out.IOS, err = ParseURL(t.IOS, ownHosts); err != nil {
			return Targets{}, fmt.Errorf("%w: ios: %w", ErrInvalidTarget, err)
		}
	}
	if t.Android != "" {
		if out.Android, err = ParseURL(t.Android, ownHosts); err != nil {
			return Targets{}, fmt.Errorf("%w: android: %w", ErrInvalidTarget, err)
		}
	}
	if len(t.Geo) > MaxGeoTargets {
		return Targets{}, fmt.Errorf("%w: at most %d countries", ErrInvalidTarget, MaxGeoTargets)
	}
	for cc, u := range t.Geo {
		code := strings.ToUpper(strings.TrimSpace(cc))
		if !isCountryCode(code) {
			return Targets{}, fmt.Errorf("%w: %q is not a two-letter country code", ErrInvalidTarget, cc)
		}
		if _, dup := out.Geo[code]; dup {
			return Targets{}, fmt.Errorf("%w: %s is listed twice", ErrInvalidTarget, code)
		}
		parsed, err := ParseURL(u, ownHosts)
		if err != nil {
			return Targets{}, fmt.Errorf("%w: %s: %w", ErrInvalidTarget, code, err)
		}
		if out.Geo == nil {
			out.Geo = map[string]string{}
		}
		out.Geo[code] = parsed
	}
	return out, nil
}

func isCountryCode(s string) bool {
	return len(s) == 2 && 'A' <= s[0] && s[0] <= 'Z' && 'A' <= s[1] && s[1] <= 'Z'
}

// Pick returns where to send a visitor: the iOS or Android target for a
// visitor on that platform, else the target for their country, else
// fallback, the link's own URL. Device comes first because an app store
// link is only useful on its own platform. userAgent is the User-Agent
// header; country is an ISO code, or empty when unknown.
func (t Targets) Pick(fallback, userAgent, country string) string {
	switch {
	case t.IOS != "" && isIOS(userAgent):
		return t.IOS
	case t.Android != "" && strings.Contains(userAgent, "Android"):
		return t.Android
	}
	if u, ok := t.Geo[country]; ok && country != "" {
		return u
	}
	return fallback
}

// isIOS spots iPhones and iPods, and iPads that say so. iPads on iPadOS 13
// and later send a Mac user agent by default, so they get the default URL.
// A substring check, not a parser: it runs on every redirect.
func isIOS(ua string) bool {
	return strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad") || strings.Contains(ua, "iPod")
}
