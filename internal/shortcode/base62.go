package shortcode

import (
	"fmt"
)

const (
	alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	base     = uint64(len(alphabet))
)

func toBase62(n uint64) string {
	var buf [Length]byte
	for i := Length - 1; i >= 0; i-- { // fill from the right
		buf[i] = alphabet[n%base]
		n /= base
	}
	return string(buf[:])
}

// index maps a byte to its position in alphabet, or -1 if it is not in it.
var index = func() [256]int8 {
	var t [256]int8
	for i := range t {
		t[i] = -1
	}
	for i := range len(alphabet) {
		t[alphabet[i]] = int8(i)
	}
	return t
}()

func fromBase62(code string) (uint64, error) {
	if len(code) != Length {
		return 0, fmt.Errorf("%w: %q", ErrInvalid, code)
	}

	var n uint64
	for i := 0; i < len(code); i++ {
		d := index[code[i]]
		if d < 0 {
			return 0, fmt.Errorf("%w: %q", ErrInvalid, code)
		}
		n = n*base + uint64(d)
	}

	return n, nil
}
