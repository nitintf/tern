package shortcode

import (
	"errors"
	"fmt"
	"testing"
)

// testKeys are well-known MurmurHash constants. Never use them outside tests.
var testKeys = [4]uint32{0x5bd1e995, 0x1b873593, 0xcc9e2d51, 0x85ebca6b}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	c := New(testKeys)
	tests := []struct {
		name string
		n    uint64
	}{
		{"zero", 0},
		{"one", 1},
		{"thousand", 1000},
		{"million", 1_000_000},
		{"largest", Max - 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := c.Encode(tt.n)
			if err != nil {
				t.Fatalf("Encode(%d): %v", tt.n, err)
			}
			if len(code) != Length {
				t.Fatalf("Encode(%d) = %q, want %d characters", tt.n, code, Length)
			}
			got, err := c.Decode(code)
			if err != nil {
				t.Fatalf("Decode(%q): %v", code, err)
			}
			if got != tt.n {
				t.Fatalf("Decode(Encode(%d)) = %d", tt.n, got)
			}
		})
	}
}

func TestEncodeIsStable(t *testing.T) {
	// The same keys must always give the same code, or stored links break.
	// If this fails after a change, the change broke every existing link.
	code, err := New(testKeys).Encode(1000)
	if err != nil {
		t.Fatal(err)
	}
	if code != "ejQ3f0S" {
		t.Fatalf("Encode(1000) = %q, want %q", code, "ejQ3f0S")
	}
}

func TestEncodeOutOfRange(t *testing.T) {
	c := New(testKeys)
	for _, n := range []uint64{Max, Max + 1, ^uint64(0)} {
		if _, err := c.Encode(n); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("Encode(%d) error = %v, want ErrOutOfRange", n, err)
		}
	}
}

func TestDecodeInvalid(t *testing.T) {
	c := New(testKeys)
	for _, code := range []string{
		"",
		"abc",
		"abcdefgh",
		"abc-efg",
		"zzzzzzz", // valid base62, but above Max: no number encodes to it
		"ZZZZZZZ",
	} {
		if _, err := c.Decode(code); !errors.Is(err, ErrInvalid) {
			t.Errorf("Decode(%q) error = %v, want ErrInvalid", code, err)
		}
	}
}

func TestNoDuplicateCodes(t *testing.T) {
	c := New(testKeys)
	const n = 1_000_000
	seen := make(map[string]uint64, n)
	for i := uint64(0); i < n; i++ {
		code, err := c.Encode(i)
		if err != nil {
			t.Fatal(err)
		}
		if prev, ok := seen[code]; ok {
			t.Fatalf("%d and %d both encode to %q", prev, i, code)
		}
		seen[code] = i
	}
}

func FuzzEncodeDecode(f *testing.F) {
	c := New(testKeys)
	f.Add(uint64(0))
	f.Add(uint64(1000))
	f.Add(Max - 1)
	f.Fuzz(func(t *testing.T, n uint64) {
		n %= Max // keep the input inside the valid range
		code, err := c.Encode(n)
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.Decode(code)
		if err != nil || got != n {
			t.Fatalf("round trip of %d via %q gave %d, %v", n, code, got, err)
		}
	})
}

func FuzzDecodeNeverPanics(f *testing.F) {
	c := New(testKeys)
	f.Add("ejQ3f0S")
	f.Add("")
	f.Add("zzzzzzz")
	f.Fuzz(func(t *testing.T, code string) {
		n, err := c.Decode(code)
		if err != nil {
			return
		}
		// Anything Decode accepts must encode back to the same code.
		again, err := c.Encode(n)
		if err != nil || again != code {
			t.Fatalf("Decode(%q) = %d, but Encode(%d) = %q, %v", code, n, n, again, err)
		}
	})
}

func BenchmarkEncode(b *testing.B) {
	c := New(testKeys)
	for i := range b.N {
		_, _ = c.Encode(uint64(i) % Max)
	}
}

func BenchmarkDecode(b *testing.B) {
	c := New(testKeys)
	code, _ := c.Encode(1000)
	b.ResetTimer()
	for range b.N {
		_, _ = c.Decode(code)
	}
}

func ExampleCodec_Encode() {
	c := New(testKeys) // in production, the keys come from config
	code, _ := c.Encode(1000)
	n, _ := c.Decode(code)
	fmt.Println(code, n)
	// Output: ejQ3f0S 1000
}
