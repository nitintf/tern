package analytics

import (
	"strings"
	"testing"

	"github.com/nitintf/tern/internal/clicks"
)

func TestRowOf(t *testing.T) {
	tests := []struct {
		name, ua, ref       string
		device, browser, os string
		bot                 bool
		host                string
	}{
		{
			"desktop chrome", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			"https://www.News.Example.com/item?id=1", DeviceDesktop, "Chrome", "macOS", false, "news.example.com",
		},
		{
			"iphone", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
			"", DeviceMobile, "Safari", "iOS", false, "",
		},
		{
			"bot", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
			"android-app://com.slack", DeviceBot, "", "", true, "",
		},
		{"no user agent", "", "", DeviceBot, "", "", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := RowOf(clicks.Click{UserAgent: tt.ua, Referrer: tt.ref})
			if r.Device != tt.device || r.IsBot != tt.bot || r.ReferrerHost != tt.host {
				t.Errorf("device %q bot %v host %q; want %q %v %q", r.Device, r.IsBot, r.ReferrerHost, tt.device, tt.bot, tt.host)
			}
			if !tt.bot && (r.Browser != tt.browser || r.OS != tt.os) {
				t.Errorf("browser %q os %q; want %q %q", r.Browser, r.OS, tt.browser, tt.os)
			}
		})
	}
}

func TestSchemaStatements(t *testing.T) {
	var n int
	for _, stmt := range strings.Split(stripComments(schema), ";") {
		if s := strings.TrimSpace(stmt); s != "" {
			n++
			if !strings.HasPrefix(s, "CREATE") && !strings.HasPrefix(s, "ALTER") {
				t.Errorf("statement %d starts %.30q", n, s)
			}
		}
	}
	if n != 5 {
		t.Errorf("%d statements, want 5", n)
	}
}
