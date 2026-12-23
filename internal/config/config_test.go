package config

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func setAPIEnv(t *testing.T) {
	t.Helper()
	t.Setenv("TERN_API_ADDR", ":8090")
	t.Setenv("TERN_PG_PRIMARY_URL", "postgres://tern:tern@localhost:5432/tern?sslmode=disable")
	t.Setenv("TERN_SHORTCODE_KEYS", "5bd1e995,1b873593,cc9e2d51,85ebca6b")
	t.Setenv("TERN_PUBLIC_URL", "http://localhost:8081")
}

func TestLoadAPI(t *testing.T) {
	setAPIEnv(t)
	t.Setenv("TERN_LOG_LEVEL", "debug")

	cfg, err := Load[API]()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTP.Addr != ":8090" {
		t.Errorf("HTTP.Addr = %q, want :8090", cfg.HTTP.Addr)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want debug", cfg.LogLevel)
	}
	if cfg.PublicURL != "http://localhost:8081" {
		t.Errorf("PublicURL = %q, want http://localhost:8081", cfg.PublicURL)
	}
	want := ShortcodeKeys{0x5bd1e995, 0x1b873593, 0xcc9e2d51, 0x85ebca6b}
	if cfg.ShortcodeKeys != want {
		t.Errorf("ShortcodeKeys were not parsed as expected")
	}
}

func TestLoadAPIErrors(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		wantErr string
	}{
		{"missing keys", "TERN_SHORTCODE_KEYS", "", "TERN_SHORTCODE_KEYS"},
		{"three keys", "TERN_SHORTCODE_KEYS", "1,2,3", "needs 4"},
		{"bad hex", "TERN_SHORTCODE_KEYS", "1,2,3,xyz", "key 4"},
		{"key too big", "TERN_SHORTCODE_KEYS", "1,2,3,123456789", "key 4"},
		{"wrong scheme", "TERN_PG_PRIMARY_URL", "mysql://localhost/tern", "must use postgres"},
		{"bad env", "TERN_ENV", "prod", "TERN_ENV must be"},
		{"bad proxy range", "TERN_API_TRUSTED_PROXIES", "10.0.0.0/8,10.0.0.1", "TRUSTED_PROXIES"},
		{"missing public URL", "TERN_PUBLIC_URL", "", "TERN_PUBLIC_URL"},
		{"public URL scheme", "TERN_PUBLIC_URL", "ftp://tern.example", "TERN_PUBLIC_URL must use http"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setAPIEnv(t)
			t.Setenv(tt.key, tt.value)

			_, err := Load[API]()
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load error = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestSecretsAreRedacted(t *testing.T) {
	keys := ShortcodeKeys{1, 2, 3, 4}
	url := Secret("postgres://tern:hunter2@localhost/tern")

	for _, s := range []string{fmt.Sprint(keys), fmt.Sprint(url), fmt.Sprintf("%v %s", keys, url)} {
		if strings.Contains(s, "hunter2") || strings.Contains(s, "1 2 3 4") {
			t.Errorf("secret leaked: %q", s)
		}
	}
}

func setRedirectEnv(t *testing.T) {
	t.Helper()
	t.Setenv("TERN_REDIRECT_ADDR", ":8081")
	t.Setenv("TERN_PG_REPLICA_URL", "postgres://tern:tern@localhost:5433/tern?sslmode=disable")
	t.Setenv("TERN_REDIS_ADDRS", "redis-1:7001")
	t.Setenv("TERN_KAFKA_BROKERS", "")
}

func TestRedirectRunsWithoutKafka(t *testing.T) {
	setRedirectEnv(t)
	cfg, err := Load[Redirect]()
	if err != nil {
		t.Fatalf("Load without Kafka: %v", err)
	}
	if cfg.Kafka.Enabled() {
		t.Error("Kafka enabled with no brokers")
	}

	t.Setenv("TERN_ENV", "production")
	t.Setenv("TERN_KAFKA_BROKERS", "kafka:9092")
	if _, err := Load[Redirect](); err == nil || !strings.Contains(err.Error(), "TERN_REDIRECT_VISITOR_KEY") {
		t.Errorf("production clicks without a visitor key: err = %v", err)
	}
}

func TestWorkerNeedsKafkaAndClickHouse(t *testing.T) {
	t.Setenv("TERN_PG_PRIMARY_URL", "postgres://tern:tern@localhost:5432/tern?sslmode=disable")
	t.Setenv("TERN_REDIS_ADDRS", "redis-1:7001")
	t.Setenv("TERN_KAFKA_BROKERS", "")
	t.Setenv("TERN_CLICKHOUSE_URL", "")
	_, err := Load[Worker]()
	if err == nil || !strings.Contains(err.Error(), "TERN_KAFKA_BROKERS") || !strings.Contains(err.Error(), "TERN_CLICKHOUSE_URL") {
		t.Fatalf("err = %v, want both named", err)
	}
	t.Setenv("TERN_KAFKA_BROKERS", "localhost:19092")
	t.Setenv("TERN_CLICKHOUSE_URL", "http://localhost:8123")
	if _, err := Load[Worker](); err == nil || !strings.Contains(err.Error(), "must use clickhouse") {
		t.Fatalf("http ClickHouse URL: err = %v", err)
	}
}
