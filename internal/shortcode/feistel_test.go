package shortcode

import "testing"

func TestScrambleIsAPermutation(t *testing.T) {
	c := New(testKeys)
	const n = 1 << 20
	seen := make(map[uint64]uint64, n)
	for i := uint64(0); i < n; i++ {
		s := c.scramble(i)
		if s >= Max {
			t.Fatalf("scramble(%d) = %d, outside the 2^40 domain", i, s)
		}
		if prev, ok := seen[s]; ok {
			t.Fatalf("scramble(%d) and scramble(%d) are both %d", prev, i, s)
		}
		seen[s] = i
		if got := c.unscramble(s); got != i {
			t.Fatalf("unscramble(scramble(%d)) = %d", i, got)
		}
	}
}

func TestScrambleHidesOrder(t *testing.T) {
	c := New(testKeys)
	a, b := c.scramble(1000), c.scramble(1001)
	if diff := int64(b) - int64(a); diff >= -1000 && diff <= 1000 {
		t.Errorf("scramble(1000) = %d and scramble(1001) = %d are too close", a, b)
	}
}

func TestDifferentKeysGiveDifferentShuffles(t *testing.T) {
	a := New(testKeys)
	b := New([4]uint32{1, 2, 3, 4})
	same := 0
	for i := uint64(0); i < 1000; i++ {
		if a.scramble(i) == b.scramble(i) {
			same++
		}
	}
	if same > 0 {
		t.Errorf("%d of 1000 numbers scrambled the same under different keys", same)
	}
}
