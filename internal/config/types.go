package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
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

	// DialHost, if set, is the host every node is reached at, keeping the
	// node's own port. Locally the nodes announce Compose hostnames
	// (redis-1...) that your machine cannot resolve, while each node's
	// port is published on localhost: set it to 127.0.0.1. Empty in
	// production.
	DialHost string `env:"TERN_REDIS_DIAL_HOST"`
}

func (r Redis) validate() error {
	if len(r.Addrs) == 0 {
		return errors.New("TERN_REDIS_ADDRS must list at least one host:port")
	}
	return nil
}

// Kafka lists the brokers to connect to. The worker needs them; for the
// redirect service they are optional (empty: clicks are not recorded).
type Kafka struct {
	Brokers []string `env:"TERN_KAFKA_BROKERS"`
}

// Enabled reports whether any broker is set.
func (k Kafka) Enabled() bool { return len(k.Brokers) > 0 }

func (k Kafka) validate(required bool) error {
	if required && len(k.Brokers) == 0 {
		return errors.New("TERN_KAFKA_BROKERS must list at least one host:port")
	}
	return nil
}

// ClickHouse is where clicks are stored, as a native-protocol URL:
// clickhouse://user:password@host:9000/database. The worker writes it;
// the API reads it for stats, and serves none when it is empty.
type ClickHouse struct {
	URL Secret `env:"TERN_CLICKHOUSE_URL"`
}

func (c ClickHouse) validate(required bool) error {
	if c.URL == "" {
		if required {
			return errors.New("TERN_CLICKHOUSE_URL is required")
		}
		return nil
	}
	return validateURL("TERN_CLICKHOUSE_URL", string(c.URL), "clickhouse")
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

// Email configures sending email (internal/email). Prefixed TERN_EMAIL_.
type Email struct {
	// Driver is "log", which writes each email to the log instead of
	// sending it, or "resend".
	Driver string `env:"DRIVER" envDefault:"log"`
	// From is the sender, such as "Tern <hello@tern.li>". With Resend its
	// domain must be verified there.
	From         string `env:"FROM"`
	ResendAPIKey Secret `env:"RESEND_API_KEY"`
}

func (e Email) validate(env string) error {
	switch e.Driver {
	case "log":
		if env == "production" {
			return errors.New("TERN_EMAIL_DRIVER=log sends nothing; production needs resend")
		}
	case "resend":
		var errs []error
		if e.ResendAPIKey == "" {
			errs = append(errs, errors.New("TERN_EMAIL_RESEND_API_KEY is required with TERN_EMAIL_DRIVER=resend"))
		}
		if _, err := mail.ParseAddress(e.From); err != nil {
			errs = append(errs, fmt.Errorf("TERN_EMAIL_FROM must be an address such as \"Tern <hello@tern.li>\": %w", err))
		}
		return errors.Join(errs...)
	default:
		return fmt.Errorf("TERN_EMAIL_DRIVER must be log or resend, not %q", e.Driver)
	}
	return nil
}

// Auth configures accounts, sessions and OAuth login.
type Auth struct {
	// SessionLifetime is the longest a session lasts; IdleTimeout ends one
	// that is unused for that long.
	SessionLifetime time.Duration `env:"SESSION_LIFETIME" envDefault:"720h"`
	IdleTimeout     time.Duration `env:"IDLE_TIMEOUT" envDefault:"168h"`
	// CookieSecure sends the session cookie over HTTPS only. It must be
	// true outside local.
	CookieSecure bool `env:"COOKIE_SECURE" envDefault:"true"`

	// BaseURL is the API's public address. OAuth providers redirect back
	// to BaseURL/auth/{provider}/callback.
	BaseURL string `env:"BASE_URL"`
	// SuccessURL is where the browser goes after an OAuth login.
	SuccessURL string `env:"SUCCESS_URL" envDefault:"/auth/me"`
	// TrustedOrigins are web app origins allowed to call the API with the
	// session cookie, such as https://app.tern.example.
	TrustedOrigins []string `env:"TRUSTED_ORIGINS"`

	// OAuth apps. A provider with an empty client ID is turned off.
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID"`
	GoogleClientSecret Secret `env:"GOOGLE_CLIENT_SECRET"`
	GitHubClientID     string `env:"GITHUB_CLIENT_ID"`
	GitHubClientSecret Secret `env:"GITHUB_CLIENT_SECRET"`
}

func (a Auth) validate(env string) error {
	var errs []error
	if a.SessionLifetime <= 0 || a.IdleTimeout <= 0 {
		errs = append(errs, errors.New("TERN_AUTH_SESSION_LIFETIME and TERN_AUTH_IDLE_TIMEOUT must be positive"))
	}
	if !a.CookieSecure && env != "local" {
		errs = append(errs, errors.New("TERN_AUTH_COOKIE_SECURE must be true outside local"))
	}
	oauth := a.GoogleClientID != "" || a.GitHubClientID != ""
	if oauth {
		errs = append(errs, validateURL("TERN_AUTH_BASE_URL", a.BaseURL, "http", "https"))
	}
	if a.GoogleClientID != "" && a.GoogleClientSecret == "" {
		errs = append(errs, errors.New("TERN_AUTH_GOOGLE_CLIENT_SECRET is required with TERN_AUTH_GOOGLE_CLIENT_ID"))
	}
	if a.GitHubClientID != "" && a.GitHubClientSecret == "" {
		errs = append(errs, errors.New("TERN_AUTH_GITHUB_CLIENT_SECRET is required with TERN_AUTH_GITHUB_CLIENT_ID"))
	}
	for _, o := range a.TrustedOrigins {
		errs = append(errs, validateURL("TERN_AUTH_TRUSTED_ORIGINS", o, "http", "https"))
	}
	return errors.Join(errs...)
}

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
