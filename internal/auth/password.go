package auth

import (
	"fmt"
	"sync"
	"unicode/utf8"

	"github.com/alexedwards/argon2id"
)

// Password policy, following NIST SP 800-63B: a minimum length and no
// composition rules ("one digit, one symbol"), which make passwords
// harder to remember without making them stronger.
const (
	MinPasswordLength = 15  // NIST's minimum for passwords used on their own
	MaxPasswordLength = 128 // in characters; long enough for passphrases
)

// argonParams are OWASP's recommended Argon2id settings: 19 MiB of memory
// and 2 passes. Hashing takes tens of milliseconds, which is nothing for
// one login and a lot for an attacker trying billions of guesses.
var argonParams = &argon2id.Params{
	Memory:      19 * 1024,
	Iterations:  2,
	Parallelism: 1,
	SaltLength:  16,
	KeyLength:   32,
}

func checkPasswordPolicy(password string) error {
	n := utf8.RuneCountInString(password)
	if n < MinPasswordLength || n > MaxPasswordLength {
		return fmt.Errorf("%w: must be %d to %d characters", ErrWeakPassword, MinPasswordLength, MaxPasswordLength)
	}
	return nil
}

// hashPassword returns an Argon2id hash in PHC format. The salt and the
// parameters are stored in the string, so it can be verified later even
// if argonParams change.
func hashPassword(password string) (string, error) {
	hash, err := argon2id.CreateHash(password, argonParams)
	if err != nil {
		return "", fmt.Errorf("auth: hash password: %w", err)
	}
	return hash, nil
}

// verifyPassword reports whether password matches hash, in constant time.
func verifyPassword(password, hash string) (bool, error) {
	ok, err := argon2id.ComparePasswordAndHash(password, hash)
	if err != nil {
		return false, fmt.Errorf("auth: verify password: %w", err)
	}
	return ok, nil
}

// dummyHash is checked against when a login has no real hash to check,
// so a login for an unknown email takes as long as one with a wrong
// password.
var dummyHash = sync.OnceValue(func() string {
	h, err := hashPassword("tern-dummy-password-for-timing")
	if err != nil {
		panic(err) // only fails if the system's random source is broken
	}
	return h
})

func burnPasswordCheck(password string) {
	_, _ = verifyPassword(password, dummyHash())
}
