package link

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// MaxURLLength is the longest destination URL Tern accepts.
const MaxURLLength = 2048

// ParseURL checks that raw is a URL Tern will redirect to and returns it
// in normalized form. ownHosts are Tern's own domains, such as "tern.sh":
// links pointing back at Tern are refused, because they can loop.
func ParseURL(raw string, ownHosts []string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%w: empty", ErrInvalidURL)
	}
	if len(raw) > MaxURLLength {
		return "", fmt.Errorf("%w: longer than %d characters", ErrInvalidURL, MaxURLLength)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: cannot be parsed", ErrInvalidURL)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%w: must start with http:// or https://", ErrInvalidURL)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: must not contain a username or password", ErrInvalidURL)
	}

	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return "", fmt.Errorf("%w: has no host", ErrInvalidURL)
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", fmt.Errorf("%w: must not point to localhost", ErrInvalidURL)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isPrivateOrLocal(ip) {
			return "", fmt.Errorf("%w: must not point to a private or local address", ErrInvalidURL)
		}
	} else if looksNumeric(host) {
		// Browsers read hosts like 2130706433, 0x7f000001 and 127.1 as IPv4
		// addresses (all of those are 127.0.0.1), but net.ParseIP does not.
		// No real domain ends in a numeric label, so refuse them all.
		return "", fmt.Errorf("%w: must use a domain name or a standard IP address", ErrInvalidURL)
	}
	for _, own := range ownHosts {
		own = strings.ToLower(own)
		if host == own || strings.HasSuffix(host, "."+own) {
			return "", fmt.Errorf("%w: must not point back to %s", ErrInvalidURL, own)
		}
	}

	return u.String(), nil
}

// looksNumeric reports whether the host's last label is a number, in
// decimal or 0x hex, which browsers would treat as part of an IPv4 address.
func looksNumeric(host string) bool {
	last := host[strings.LastIndexByte(host, '.')+1:]
	if strings.HasPrefix(last, "0x") {
		last = last[2:]
		return last == "" || strings.Trim(last, "0123456789abcdef") == ""
	}
	return last != "" && strings.Trim(last, "0123456789") == ""
}

// isPrivateOrLocal reports whether ip is not reachable on the public
// internet: loopback, private ranges, link-local, multicast or 0.0.0.0.
func isPrivateOrLocal(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast()
}
