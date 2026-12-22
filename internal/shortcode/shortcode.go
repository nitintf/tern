// Package shortcode turns unique numbers into 7-character codes and back.
// See docs/short-codes.md for why it works this way.
package shortcode

import (
	"errors"
	"fmt"
)

const (
	// Length is the size of every generated code.
	Length = 7

	// Max is the number of codes the codec can produce: 2^40.
	Max = uint64(1) << (2 * halfBits)
)

var (
	// ErrOutOfRange means Encode was given a number >= Max.
	ErrOutOfRange = errors.New("shortcode: number out of range")

	// ErrInvalid means Decode was given a string that is not a code
	// this package could have produced.
	ErrInvalid = errors.New("shortcode: invalid code")
)

// Codec scrambles with a fixed set of keys. Never change the keys after launch.
type Codec struct {
	keys [4]uint32
}

// New returns a Codec that scrambles with the given keys.
// Load the keys from config; never change them after launch.
func New(keys [4]uint32) *Codec {
	return &Codec{keys: keys}
}

// Encode turns a unique number into a 7-character code.
func (c *Codec) Encode(n uint64) (string, error) {
	if n >= Max {
		return "", fmt.Errorf("%w: %d", ErrOutOfRange, n)
	}
	return toBase62(c.scramble(n)), nil
}

// Decode turns a code back into the number it was made from.
func (c *Codec) Decode(code string) (uint64, error) {
	s, err := fromBase62(code)
	if err != nil {
		return 0, err
	}
	if s >= Max {
		return 0, fmt.Errorf("%w: %q", ErrInvalid, code)
	}
	return c.unscramble(s), nil
}
