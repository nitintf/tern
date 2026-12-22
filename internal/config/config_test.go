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
	if cfg.IDBlockSize != 1000 {
		t.Errorf("IDBlockSize = %d, want the default 1000", cfg.IDBlockSize)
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
		{"zero block", "TERN_ID_BLOCK_SIZE", "0", "TERN_ID_BLOCK_SIZE"},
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
