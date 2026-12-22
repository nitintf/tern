package link

import (
	"errors"
	"strings"
	"testing"
)

var testOwnHosts = []string{"tern.sh"}

func TestParseURLAccepts(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"https", "https://example.com/blog/post?id=7#top", "https://example.com/blog/post?id=7#top"},
		{"http", "http://example.com", "http://example.com"},
		{"port", "https://example.com:8443/x", "https://example.com:8443/x"},
		{"trims spaces", "  https://example.com/x \n", "https://example.com/x"},
		{"uppercase scheme", "HTTPS://example.com", "https://example.com"},
		{"public IPv4", "http://8.8.8.8/dns", "http://8.8.8.8/dns"},
		{"public IPv6", "http://[2001:4860:4860::8888]/", "http://[2001:4860:4860::8888]/"},
		{"lookalike of own host", "https://notern.sh/x", "https://notern.sh/x"},
		{"own host as a path", "https://example.com/tern.sh", "https://example.com/tern.sh"},
		{"digits inside a domain", "https://web3.example.com", "https://web3.example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseURL(tt.raw, testOwnHosts)
			if err != nil {
				t.Fatalf("ParseURL(%q): %v", tt.raw, err)
			}
			if got != tt.want {
				t.Errorf("ParseURL(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseURLRejects(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantMsg string // part of the error message that names the failed check
	}{
		{"empty", "", "empty"},
		{"only spaces", "   ", "empty"},
		{"too long", "https://example.com/" + strings.Repeat("a", MaxURLLength), "longer than"},
		{"unparseable", "http://[::1", "cannot be parsed"},
		{"control character", "https://exa\x7fmple.com", "cannot be parsed"},

		{"javascript", "javascript:alert(1)", "http:// or https://"},
		{"data", "data:text/html,<script>alert(1)</script>", "http:// or https://"},
		{"file", "file:///etc/passwd", "http:// or https://"},
		{"ftp", "ftp://example.com", "http:// or https://"},
		{"no scheme", "example.com", "http:// or https://"},
		{"scheme-relative", "//example.com", "http:// or https://"},

		{"user before @", "https://google.com@evil.com", "username or password"},
		{"user and password", "https://user:pass@example.com", "username or password"},

		{"no host", "http:///path", "no host"},
		{"port only", "http://:80", "no host"},

		{"localhost", "http://localhost:8080", "localhost"},
		{"localhost uppercase", "http://LOCALHOST", "localhost"},
		{"localhost trailing dot", "http://localhost.", "localhost"},
		{"localhost subdomain", "http://admin.localhost", "localhost"},

		{"loopback", "http://127.0.0.1", "private or local"},
		{"private 10", "http://10.0.0.5", "private or local"},
		{"private 172", "http://172.16.0.1", "private or local"},
		{"private 192", "http://192.168.1.1/admin", "private or local"},
		{"cloud metadata", "http://169.254.169.254/latest/meta-data", "private or local"},
		{"unspecified", "http://0.0.0.0", "private or local"},
		{"IPv6 loopback", "http://[::1]", "private or local"},
		{"IPv6 private", "http://[fd00::1]", "private or local"},
		{"IPv4-mapped IPv6", "http://[::ffff:127.0.0.1]", "private or local"},

		{"decimal IP", "http://2130706433", "standard IP address"},
		{"hex IP", "http://0x7f000001", "standard IP address"},
		{"short IP", "http://127.1", "standard IP address"},
		{"octal IP", "http://0177.0.0.1", "standard IP address"},

		{"own host", "https://tern.sh/abc", "point back"},
		{"own subdomain", "https://www.tern.sh/abc", "point back"},
		{"own host uppercase", "https://TERN.SH/abc", "point back"},
		{"own host trailing dot", "https://tern.sh./abc", "point back"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseURL(tt.raw, testOwnHosts)
			if !errors.Is(err, ErrInvalidURL) {
				t.Fatalf("ParseURL(%q) error = %v, want ErrInvalidURL", tt.raw, err)
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("ParseURL(%q) error = %q, want it to mention %q", tt.raw, err, tt.wantMsg)
			}
		})
	}
}

func TestParseURLLengthLimit(t *testing.T) {
	prefix := "https://example.com/"
	atLimit := prefix + strings.Repeat("a", MaxURLLength-len(prefix))
	if _, err := ParseURL(atLimit, nil); err != nil {
		t.Errorf("URL of exactly %d characters rejected: %v", MaxURLLength, err)
	}
	if _, err := ParseURL(atLimit+"a", nil); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("URL of %d characters accepted", MaxURLLength+1)
	}
}

func TestParseURLWithoutOwnHosts(t *testing.T) {
	if _, err := ParseURL("https://tern.sh/abc", nil); err != nil {
		t.Errorf("with no own hosts configured, tern.sh should be allowed: %v", err)
	}
}

func FuzzParseURL(f *testing.F) {
	for _, s := range []string{"https://example.com", "javascript:alert(1)", "http://[::1]", "http://2130706433"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got, err := ParseURL(raw, testOwnHosts)
		if err != nil {
			if !errors.Is(err, ErrInvalidURL) {
				t.Fatalf("ParseURL(%q) returned an error that is not ErrInvalidURL: %v", raw, err)
			}
			return
		}
		// Whatever ParseURL accepts must stay accepted, unchanged, when parsed again.
		again, err := ParseURL(got, testOwnHosts)
		if err != nil || again != got {
			t.Fatalf("ParseURL(%q) = %q, but parsing that again gave %q, %v", raw, got, again, err)
		}
	})
}
