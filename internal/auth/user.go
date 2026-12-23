package auth

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// MaxEmailLength is the longest email address accepted (RFC 5321).
const MaxEmailLength = 254

// User is an account.
type User struct {
	ID    int64
	Email string // lowercase, as NormalizeEmail returns it
	// SessionVersion is stored in each session; sessions with an older
	// version are no longer valid.
	SessionVersion int32
	CreatedAt      time.Time
}

// NormalizeEmail checks that raw is a plain email address and returns it
// trimmed and lowercased, the form stored in the database. Lowercasing
// the whole address means "Ann@x.com" and "ann@x.com" are one account,
// which is what users expect, though the standard allows them to differ.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > MaxEmailLength {
		return "", fmt.Errorf("%w: must be 1 to %d characters", ErrInvalidEmail, MaxEmailLength)
	}
	addr, err := mail.ParseAddress(email)
	// ParseAddress also accepts "Name <a@b.c>"; only the bare address is allowed.
	if err != nil || addr.Address != email {
		return "", fmt.Errorf("%w: not an email address", ErrInvalidEmail)
	}
	_, domain, _ := strings.Cut(email, "@")
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", fmt.Errorf("%w: the domain must look like example.com", ErrInvalidEmail)
	}
	return email, nil
}
