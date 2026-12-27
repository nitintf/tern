// Package config loads each binary's settings from environment variables.
//
// Only packages under cmd/ should import it. Everything else takes plain
// values, so it stays easy to test and does not care where settings come from.
//
// Each binary has its own struct (API, Redirect, Worker) built from the
// shared pieces in types.go, so a binary only requires the variables it
// actually uses.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/caarlos0/env/v11"
)

// Load reads environment variables into T, then runs T's Validate method.
//
//	cfg, err := config.Load[config.API]()
func Load[T interface{ Validate() error }]() (T, error) {
	cfg, err := env.ParseAs[T]()
	if err != nil {
		var zero T
		return zero, fmt.Errorf("config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		var zero T
		return zero, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

// Environments the binaries know about.
const (
	EnvLocal      = "local"
	EnvStaging    = "staging"
	EnvProduction = "production"
)

// Common is embedded in every binary's config.
type Common struct {
	Env      string     `env:"TERN_ENV" envDefault:"local"`
	LogLevel slog.Level `env:"TERN_LOG_LEVEL" envDefault:"info"`
}

// IsProduction reports whether the binary runs in production.
func (c Common) IsProduction() bool { return c.Env == EnvProduction }

func (c Common) validateCommon() error {
	switch c.Env {
	case EnvLocal, EnvStaging, EnvProduction:
		return nil
	default:
		return fmt.Errorf("TERN_ENV must be %s, %s or %s, got %q",
			EnvLocal, EnvStaging, EnvProduction, c.Env)
	}
}

// API is the config for cmd/api.
type API struct {
	Common
	HTTP          HTTP          `envPrefix:"TERN_API_"`
	Primary       Postgres      `envPrefix:"TERN_PG_PRIMARY_"`
	ShortcodeKeys ShortcodeKeys `env:"TERN_SHORTCODE_KEYS,required,notEmpty"`

	// PublicURL is where short links are served, such as https://tern.example.
	// Responses build short_url from it, and links to its host are refused.
	PublicURL string `env:"TERN_PUBLIC_URL,required,notEmpty"`

	Auth  Auth  `envPrefix:"TERN_AUTH_"`
	Email Email `envPrefix:"TERN_EMAIL_"`

	// ClickHouse serves GET /stats. Empty: no stats routes.
	ClickHouse ClickHouse

	// SafeBrowsingAPIKey turns on the Safe Browsing check of new links.
	// Required in production.
	SafeBrowsingAPIKey Secret `env:"TERN_SAFE_BROWSING_API_KEY"`
	// SafeBrowsingEndpoint replaces Google's Lookup API address, to test
	// against a fake. Empty: Google.
	SafeBrowsingEndpoint string `env:"TERN_SAFE_BROWSING_ENDPOINT"`
}

// Validate reports every problem with the API config at once.
func (c API) Validate() error {
	return errors.Join(
		c.validateCommon(),
		c.HTTP.validate("TERN_API_"),
		c.Primary.validate("TERN_PG_PRIMARY_"),
		validateURL("TERN_PUBLIC_URL", c.PublicURL, "http", "https"),
		c.Auth.validate(c.Env),
		c.Email.validate(c.Env),
		c.ClickHouse.validate(false),
		requireInProduction(c.Common, "TERN_SAFE_BROWSING_API_KEY", c.SafeBrowsingAPIKey),
		optionalURL("TERN_SAFE_BROWSING_ENDPOINT", c.SafeBrowsingEndpoint),
	)
}

// optionalURL checks u as an http or https URL, if it is set.
func optionalURL(name, u string) error {
	if u == "" {
		return nil
	}
	return validateURL(name, u, "http", "https")
}

// requireInProduction fails when value is empty in production.
func requireInProduction(c Common, name string, value Secret) error {
	if c.IsProduction() && value == "" {
		return fmt.Errorf("%s is required in production", name)
	}
	return nil
}

// Redirect is the config for cmd/redirect. It reads from the replica and
// never needs the shortcode keys: it looks codes up as they are.
type Redirect struct {
	Common
	HTTP    HTTP     `envPrefix:"TERN_REDIRECT_"`
	Replica Postgres `envPrefix:"TERN_PG_REPLICA_"`
	Redis   Redis

	// Kafka is where clicks are published. No brokers: clicks are not
	// recorded, and redirects work the same.
	Kafka       Kafka
	ClicksTopic string `env:"TERN_KAFKA_CLICKS_TOPIC" envDefault:"tern.clicks"`
	// VisitorKey keys the hash that counts unique visitors without
	// storing IPs. Every instance needs the same key. Empty: a random key
	// per process, so unique counts restart with it. Required in
	// production when clicks are on.
	VisitorKey Secret `env:"TERN_REDIRECT_VISITOR_KEY"`
	// CountryHeader is the request header a CDN puts the visitor's
	// country in, such as CF-IPCountry. Read only from trusted proxies.
	CountryHeader string `env:"TERN_REDIRECT_COUNTRY_HEADER"`
	// CityHeader and RegionHeader are the same for the visitor's city
	// and region, such as CF-IPCity and CF-Region (Cloudflare's "Add
	// visitor location headers" managed transform).
	CityHeader   string `env:"TERN_REDIRECT_CITY_HEADER"`
	RegionHeader string `env:"TERN_REDIRECT_REGION_HEADER"`

	// HomeURL is where / redirects, such as the web app. Empty: / is a 404.
	HomeURL string `env:"TERN_REDIRECT_HOME_URL"`
	// CacheSize is how many lookups each instance keeps in memory. 0
	// turns the memory cache off, to measure the layers behind it.
	CacheSize int `env:"TERN_REDIRECT_CACHE_SIZE" envDefault:"100000"`
	// UseRedis false skips Redis and reads Postgres on every memory miss,
	// to measure what Redis saves.
	UseRedis bool `env:"TERN_REDIRECT_USE_REDIS" envDefault:"true"`
}

// Validate reports every problem with the Redirect config at once.
func (c Redirect) Validate() error {
	errs := []error{
		c.validateCommon(),
		c.HTTP.validate("TERN_REDIRECT_"),
		c.Replica.validate("TERN_PG_REPLICA_"),
		c.Redis.validate(),
		c.Kafka.validate(false),
	}
	if c.IsProduction() && c.Kafka.Enabled() && c.VisitorKey == "" {
		errs = append(errs, errors.New("TERN_REDIRECT_VISITOR_KEY is required in production when clicks are recorded"))
	}
	if c.HomeURL != "" {
		errs = append(errs, validateURL("TERN_REDIRECT_HOME_URL", c.HomeURL, "http", "https"))
	}
	if c.CacheSize < 0 {
		errs = append(errs, errors.New("TERN_REDIRECT_CACHE_SIZE must not be negative"))
	}
	return errors.Join(errs...)
}

// Worker is the config for cmd/worker.
type Worker struct {
	Common
	HealthAddr    string   `env:"TERN_WORKER_HEALTH_ADDR" envDefault:":8092"`
	Primary       Postgres `envPrefix:"TERN_PG_PRIMARY_"`
	Redis         Redis
	Kafka         Kafka
	ClickHouse    ClickHouse
	LinksTopic    string   `env:"TERN_KAFKA_LINKS_TOPIC" envDefault:"tern.link"`
	ClicksTopic   string   `env:"TERN_KAFKA_CLICKS_TOPIC" envDefault:"tern.clicks"`
	GroupID       string   `env:"TERN_KAFKA_GROUP_ID" envDefault:"tern-worker"`
	EdgePurgeURLs []string `env:"TERN_EDGE_PURGE_URLS"`
	// SafeBrowsingAPIKey turns on the daily rescan of active links.
	// Required in production.
	SafeBrowsingAPIKey Secret `env:"TERN_SAFE_BROWSING_API_KEY"`
	// SafeBrowsingEndpoint replaces Google's Lookup API address, to test
	// against a fake. Empty: Google.
	SafeBrowsingEndpoint string `env:"TERN_SAFE_BROWSING_ENDPOINT"`
	// SafetyScanInterval is how often the rescan job checks a batch of
	// up to 500 links: one Safe Browsing request.
	SafetyScanInterval time.Duration `env:"TERN_SAFETY_SCAN_INTERVAL" envDefault:"1m"`
	// SafetyRecheckAfter is how long a URL found safe goes unchecked.
	SafetyRecheckAfter time.Duration `env:"TERN_SAFETY_RECHECK_AFTER" envDefault:"24h"`

	// OutboxRetention is how long outbox rows are kept after they are
	// written. Debezium does not need them; they help debugging.
	OutboxRetention time.Duration `env:"TERN_OUTBOX_RETENTION" envDefault:"24h"`
	// OutboxCleanupInterval is how often old outbox rows are deleted.
	OutboxCleanupInterval time.Duration `env:"TERN_OUTBOX_CLEANUP_INTERVAL" envDefault:"10m"`
	// DebeziumSlot is the replication slot Debezium reads from. Its lag
	// is logged after each cleanup.
	DebeziumSlot string `env:"TERN_DEBEZIUM_SLOT" envDefault:"debezium"`
}

// Validate reports every problem with the Worker config at once.
func (c Worker) Validate() error {
	errs := []error{
		c.validateCommon(),
		c.Primary.validate("TERN_PG_PRIMARY_"),
		c.Redis.validate(),
		c.Kafka.validate(true),
		c.ClickHouse.validate(true),
	}
	for _, u := range c.EdgePurgeURLs {
		errs = append(errs, validateURL("TERN_EDGE_PURGE_URLS", u, "http", "https"))
	}
	if c.OutboxRetention <= 0 || c.OutboxCleanupInterval <= 0 {
		errs = append(errs, errors.New("TERN_OUTBOX_RETENTION and TERN_OUTBOX_CLEANUP_INTERVAL must be greater than 0"))
	}
	if c.SafetyScanInterval <= 0 || c.SafetyRecheckAfter <= 0 {
		errs = append(errs, errors.New("TERN_SAFETY_SCAN_INTERVAL and TERN_SAFETY_RECHECK_AFTER must be greater than 0"))
	}
	errs = append(errs,
		requireInProduction(c.Common, "TERN_SAFE_BROWSING_API_KEY", c.SafeBrowsingAPIKey),
		optionalURL("TERN_SAFE_BROWSING_ENDPOINT", c.SafeBrowsingEndpoint))
	return errors.Join(errs...)
}
