package shortcode

const (
	halfBits = 20
	halfMask = 1<<halfBits - 1
)

// round mixes one half with a key. It never has to be reversed.
func round(r, k uint32) uint32 {
	x := (r ^ k) * 0x45d9f3b // XOR in the key, then multiply to spread the bits
	x ^= x >> 16             // fold the high bits back into the low ones
	return x & halfMask      // keep 20 bits
}

func (c *Codec) scramble(n uint64) uint64 {
	l, r := uint32(n>>halfBits)&halfMask, uint32(n)&halfMask // split
	for _, k := range c.keys {
		l, r = r, l^round(r, k)
	}
	return uint64(l)<<halfBits | uint64(r) // join
}

func (c *Codec) unscramble(n uint64) uint64 {
	l, r := uint32(n>>halfBits)&halfMask, uint32(n)&halfMask
	for i := len(c.keys) - 1; i >= 0; i-- { // same keys, reverse order
		l, r = r^round(l, c.keys[i]), l
	}
	return uint64(l)<<halfBits | uint64(r)
}
