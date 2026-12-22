package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// HTTP is a server's listen address and shutdown grace period. Each binary
// gives it its own prefix, such as TERN_API_ADDR.
type HTTP struct {
	Addr            string        `env:"ADDR,required,notEmpty"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`

	// DrainDelay is how long the server keeps serving after SIGTERM while
	// /readyz reports 503, so the load balancer stops sending new
	// requests before connections close. Set it to 0 locally.
	DrainDelay time.Duration `env:"DRAIN_DELAY" envDefault:"5s"`

	// TrustedProxies lists the address ranges (CIDRs) of the load balancers
	// in front, such as 10.0.0.0/8. The client IP is read from the
	// X-Forwarded-For hops they added. Empty means no proxy: the client IP
	// is the TCP peer, and X-Forwarded-For is ignored, so it cannot be faked.
	TrustedProxies []string `env:"TRUSTED_PROXIES"`
}

func (h HTTP) validate(prefix string) error {
	var errs []error
	if h.ShutdownTimeout <= 0 {
		errs = append(errs, fmt.Errorf("%sSHUTDOWN_TIMEOUT must be greater than 0", prefix))
	}
	if h.DrainDelay < 0 {
		errs = append(errs, fmt.Errorf("%sDRAIN_DELAY must not be negative", prefix))
	}
	for _, p := range h.TrustedProxies {
		if _, err := netip.ParsePrefix(p); err != nil {
			errs = append(errs, fmt.Errorf("%sTRUSTED_PROXIES: %q is not a CIDR range such as 10.0.0.0/8", prefix, p))
		}
	}
	return errors.Join(errs...)
}

// Postgres is one database connection. Prefixed TERN_PG_PRIMARY_ or
// TERN_PG_REPLICA_.
type Postgres struct {
	URL      Secret `env:"URL,required,notEmpty"`
	MaxConns int32  `env:"MAX_CONNS" envDefault:"10"`
}

func (p Postgres) validate(prefix string) error {
	errs := []error{validateURL(prefix+"URL", string(p.URL), "postgres", "postgresql")}
	if p.MaxConns <= 0 {
		errs = append(errs, fmt.Errorf("%sMAX_CONNS must be greater than 0", prefix))
	}
	return errors.Join(errs...)
}

// Redis lists the cluster's seed nodes. The client finds the rest.
type Redis struct {
	Addrs []string `env:"TERN_REDIS_ADDRS,required,notEmpty"`
}

func (r Redis) validate() error {
	if len(r.Addrs) == 0 {
		return errors.New("TERN_REDIS_ADDRS must list at least one host:port")
	}
	return nil
}

// Kafka lists the brokers to connect to.
type Kafka struct {
	Brokers []string `env:"TERN_KAFKA_BROKERS,required,notEmpty"`
}

func (k Kafka) validate() error {
	if len(k.Brokers) == 0 {
		return errors.New("TERN_KAFKA_BROKERS must list at least one host:port")
	}
	return nil
}

// ShortcodeKeys are the four Feistel round keys, written as comma-separated
// hex: "a3f09c12,7be4d018,4c11e9a7,d02f5b63". Generate them once with
// `openssl rand -hex 16` and never change them after launch.
//
// ShortcodeKeys can be passed straight to shortcode.New.
type ShortcodeKeys [4]uint32

// UnmarshalText lets the env library parse the variable into four keys.
func (k *ShortcodeKeys) UnmarshalText(text []byte) error {
	parts := strings.Split(string(text), ",")
	if len(parts) != len(k) {
		return fmt.Errorf("TERN_SHORTCODE_KEYS needs %d comma-separated hex keys, got %d (generate with: openssl rand -hex 16)", len(k), len(parts))
	}
	for i, p := range parts {
		v, err := strconv.ParseUint(strings.TrimSpace(p), 16, 32)
		if err != nil {
			return fmt.Errorf("TERN_SHORTCODE_KEYS key %d is not a 32-bit hex number", i+1)
		}
		k[i] = uint32(v)
	}
	return nil
}

// String keeps the keys out of fmt output and error messages.
func (ShortcodeKeys) String() string { return "[redacted]" }

// LogValue keeps the keys out of slog output.
func (ShortcodeKeys) LogValue() slog.Value { return slog.StringValue("[redacted]") }

// Secret is a string that never prints itself: use it for passwords,
// API keys and URLs that carry credentials. Convert with string(s) only
// where the real value is needed.
type Secret string

// String keeps the value out of fmt output and error messages.
func (Secret) String() string { return "[redacted]" }

// LogValue keeps the value out of slog output.
func (Secret) LogValue() slog.Value { return slog.StringValue("[redacted]") }

func validateURL(name, raw string, schemes ...string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%s is not a valid URL", name)
	}
	if !slices.Contains(schemes, u.Scheme) {
		return fmt.Errorf("%s must use %s, got %q", name, strings.Join(schemes, " or "), u.Scheme)
	}
	return nil
}
