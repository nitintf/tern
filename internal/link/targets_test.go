package link

import (
	"errors"
	"testing"
)

const (
	uaIPhone  = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1"
	uaAndroid = "Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	uaMac     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

func TestPick(t *testing.T) {
	tg := Targets{
		IOS:     "https://apps.apple.com/app/id1",
		Android: "https://play.google.com/store/apps/details?id=x",
		Geo:     map[string]string{"DE": "https://example.de/"},
	}
	for _, tt := range []struct {
		name, ua, country, want string
	}{
		{"iphone", uaIPhone, "", tg.IOS},
		{"iphone in germany: device first", uaIPhone, "DE", tg.IOS},
		{"android", uaAndroid, "US", tg.Android},
		{"desktop in germany", uaMac, "DE", "https://example.de/"},
		{"desktop elsewhere", uaMac, "FR", "https://example.com/"},
		{"unknown country", uaMac, "", "https://example.com/"},
	} {
		if got := tg.Pick("https://example.com/", tt.ua, tt.country); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
	if got := (Targets{}).Pick("https://example.com/", uaIPhone, "DE"); got != "https://example.com/" {
		t.Errorf("no targets: got %s", got)
	}
}

func TestParseTargets(t *testing.T) {
	got, err := ParseTargets(Targets{IOS: " https://apps.apple.com/x ", Geo: map[string]string{"de": "https://example.de"}}, []string{"tern.li"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Geo["DE"] == "" || got.IOS != "https://apps.apple.com/x" {
		t.Errorf("got %+v", got)
	}
	if z, err := ParseTargets(Targets{Geo: map[string]string{}}, nil); err != nil || z.Geo != nil || !z.IsZero() {
		t.Errorf("empty geo: %+v, %v", z, err)
	}
	for _, bad := range []Targets{
		{IOS: "ftp://x.example"},
		{Android: "https://tern.li/loop"},
		{Geo: map[string]string{"Germany": "https://example.de"}},
		{Geo: map[string]string{"de": "https://example.de", "DE": "https://example.de/2"}},
		{Geo: map[string]string{"DE": "not a url"}},
	} {
		if _, err := ParseTargets(bad, []string{"tern.li"}); !errors.Is(err, ErrInvalidTarget) {
			t.Errorf("%+v: err = %v, want ErrInvalidTarget", bad, err)
		}
	}
}
