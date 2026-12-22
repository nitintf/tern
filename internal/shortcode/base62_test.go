package shortcode

import (
	"errors"
	"testing"
)

func TestToBase62(t *testing.T) {
	tests := []struct {
		n    uint64
		want string
	}{
		{0, "0000000"},
		{61, "000000Z"},
		{62, "0000010"},
		{1000, "00000g8"},
		{3843, "00000ZZ"},
		{Max - 1, "jmaiJOv"},
		{3521614606207, "ZZZZZZZ"}, // 62^7 - 1, the largest 7-character value
	}
	for _, tt := range tests {
		if got := toBase62(tt.n); got != tt.want {
			t.Errorf("toBase62(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestFromBase62(t *testing.T) {
	for _, n := range []uint64{0, 1, 61, 62, 1000, Max - 1, 3521614606207} {
		got, err := fromBase62(toBase62(n))
		if err != nil {
			t.Fatalf("fromBase62(toBase62(%d)): %v", n, err)
		}
		if got != n {
			t.Errorf("fromBase62(toBase62(%d)) = %d", n, got)
		}
	}
}

func TestFromBase62Invalid(t *testing.T) {
	for _, code := range []string{
		"",           // empty
		"abc",        // too short
		"abcdefgh",   // too long
		"abc-efg",    // '-' is not in the alphabet
		"abc efg",    // nor is a space
		"abcdéf",     // é is two bytes, so this is 7 bytes with non-alphabet ones
		"abc\x00efg", // NUL byte
	} {
		if _, err := fromBase62(code); !errors.Is(err, ErrInvalid) {
			t.Errorf("fromBase62(%q) error = %v, want ErrInvalid", code, err)
		}
	}
}
