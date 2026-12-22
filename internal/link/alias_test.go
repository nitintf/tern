package link

import (
	"errors"
	"strings"
	"testing"

	"github.com/nitintf/tern/internal/shortcode"
)

func TestParseAliasAccepts(t *testing.T) {
	for _, alias := range []string{
		"abc",                   // shortest allowed
		strings.Repeat("a", 50), // longest allowed
		"launch",                // 6 characters, no separator needed
		"launch12",              // 8 characters, no separator needed
		"lau-nch",               // 7 characters with a hyphen
		"go_2026",               // 7 characters with an underscore
		"launch-2026",
		"Summer_Sale", // case is kept
		"a-b_c",
		"apis", // close to a reserved word, but not one
	} {
		got, err := ParseAlias(alias)
		if err != nil {
			t.Errorf("ParseAlias(%q): %v", alias, err)
			continue
		}
		if got != alias {
			t.Errorf("ParseAlias(%q) = %q, want it unchanged", alias, got)
		}
	}
}

func TestParseAliasRejects(t *testing.T) {
	tests := []struct {
		name    string
		alias   string
		wantMsg string
	}{
		{"empty", "", "3 to 50"},
		{"too short", "ab", "3 to 50"},
		{"too long", strings.Repeat("a", 51), "3 to 50"},
		{"space", "my link", "only letters"},
		{"slash", "a/b", "only letters"},
		{"dot", "a.b", "only letters"},
		{"accented letter", "café", "only letters"},
		{"cyrillic lookalike", "pаypal", "only letters"}, // the а is Cyrillic
		{"emoji", "go🚀go", "only letters"},
		{"starts with hyphen", "-launch", "start and end"},
		{"ends with underscore", "launch_", "start and end"},
		{"7 letters", "abcdefg", "cannot clash"},
		{"7 letters and digits", "launch1", "cannot clash"},
		{"7 with trailing hyphen", "launch-", "start and end"},
		{"reserved", "api", "reserved"},
		{"reserved uppercase", "API", "reserved"},
		{"reserved mixed case", "Admin", "reserved"},
		{"reserved health", "health", "reserved"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseAlias(tt.alias)
			if !errors.Is(err, ErrInvalidAlias) {
				t.Fatalf("ParseAlias(%q) error = %v, want ErrInvalidAlias", tt.alias, err)
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("ParseAlias(%q) error = %q, want it to mention %q", tt.alias, err, tt.wantMsg)
			}
		})
	}
}

// TestGeneratedCodesAreNeverValidAliases is the guarantee docs/short-codes.md
// promises: no alias can ever be a code the system generates.
func TestGeneratedCodesAreNeverValidAliases(t *testing.T) {
	c := shortcode.New([4]uint32{0x5bd1e995, 0x1b873593, 0xcc9e2d51, 0x85ebca6b})
	for n := uint64(0); n < 100_000; n++ {
		code, err := c.Encode(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseAlias(code); err == nil {
			t.Fatalf("generated code %q (from %d) was accepted as an alias", code, n)
		}
	}
}

func FuzzParseAlias(f *testing.F) {
	for _, s := range []string{"launch-2026", "abcdefg", "api", "café"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, alias string) {
		if _, err := ParseAlias(alias); err != nil {
			if !errors.Is(err, ErrInvalidAlias) {
				t.Fatalf("ParseAlias(%q) returned an error that is not ErrInvalidAlias: %v", alias, err)
			}
			return
		}
		// Anything accepted must never be shaped like a generated code.
		if len(alias) == shortcode.Length && !strings.ContainsAny(alias, "-_") {
			t.Fatalf("ParseAlias accepted %q, which looks like a generated code", alias)
		}
	})
}
