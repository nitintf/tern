package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nitintf/tern/internal/email"
	"github.com/nitintf/tern/internal/store"
)

// Sign-in by email. The user types their address; Tern emails a one-time
// link and the same sign-in as a 6-digit code (for reading the email on
// another device). Either one signs in, and creates the account on first
// use, so signing in also proves the address is theirs.
const (
	// LoginTTL is how long a link and code work.
	LoginTTL = 15 * time.Minute
	// maxCodeAttempts wrong codes end a sign-in email: a million codes
	// at 5 guesses each is not guessable.
	maxCodeAttempts = 5
	// maxEmailsPerHour limits sign-in emails to one address, so Tern
	// cannot be used to flood someone's inbox.
	maxEmailsPerHour = 5
)

// LoginToken is one sign-in email, as stored. Only hashes of the link's
// token and the code are kept.
type LoginToken struct {
	ID        int64
	Email     string
	TokenHash []byte
	CodeHash  []byte
	Attempts  int
	ExpiresAt time.Time
}

// Mailer sends email. *email.Sender implementations satisfy it.
type Mailer interface {
	Send(ctx context.Context, m email.Message) error
}

var (
	// ErrTooManyEmails means the address got maxEmailsPerHour sign-in
	// emails in the last hour.
	ErrTooManyEmails = errors.New("auth: too many sign-in emails")
	// ErrInvalidLink means a sign-in link is unknown, used or expired.
	ErrInvalidLink = errors.New("auth: sign-in link is invalid or expired")
	// ErrInvalidCode means a sign-in code is wrong, used or expired.
	ErrInvalidCode = errors.New("auth: sign-in code is invalid or expired")
)

// StartEmailLogin emails a sign-in link and code to rawEmail. redirect is
// a path in the web app to open after signing in, such as /links; it is
// dropped unless it is a plain path. The result is the same whether or
// not the address has an account, so it cannot be used to find accounts.
func (s *Service) StartEmailLogin(ctx context.Context, rawEmail, redirect string) error {
	addr, err := NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	n, err := s.store.CountLoginTokensSince(ctx, addr, time.Now().Add(-time.Hour))
	if err != nil {
		return err
	}
	if n >= maxEmailsPerHour {
		return ErrTooManyEmails
	}

	token := rand.Text() // 26 base32 characters, 130 bits
	code, err := sixDigits()
	if err != nil {
		return err
	}
	tokenHash := hashToken(token)
	id, err := s.store.CreateLoginToken(ctx, LoginToken{
		Email:     addr,
		TokenHash: tokenHash,
		CodeHash:  hashCode(tokenHash, code),
		ExpiresAt: time.Now().Add(LoginTTL),
	})
	if err != nil {
		return err
	}

	tmpl := email.SignIn
	if _, err := s.store.GetUserByEmail(ctx, addr); errors.Is(err, store.ErrNotFound) {
		tmpl = email.SignUp
	} else if err != nil {
		return err
	}
	return s.mailer.Send(ctx, email.Message{
		To:       addr,
		Template: tmpl,
		Data: email.MagicLinkData{
			Email:        addr,
			URL:          s.loginLink(token, redirect),
			Code:         code,
			ValidMinutes: int(LoginTTL / time.Minute),
		},
		// The row is new for every request, so a key per row only
		// guards against our own retries sending twice.
		IdempotencyKey: "login-" + strconv.FormatInt(id, 10),
	})
}

// VerifyEmailLink signs in with the token from a sign-in link. created
// reports whether the account was created by this sign-in.
func (s *Service) VerifyEmailLink(ctx context.Context, token string) (u User, created bool, err error) {
	if token == "" {
		return User{}, false, ErrInvalidLink
	}
	addr, err := s.store.ConsumeLoginTokenByHash(ctx, hashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return User{}, false, ErrInvalidLink
	}
	if err != nil {
		return User{}, false, err
	}
	return s.signInEmail(ctx, addr)
}

// VerifyEmailCode signs in with the code from the newest sign-in email
// sent to rawEmail.
func (s *Service) VerifyEmailCode(ctx context.Context, rawEmail, code string) (u User, created bool, err error) {
	addr, err := NormalizeEmail(rawEmail)
	code = strings.TrimSpace(code)
	if err != nil || len(code) != 6 {
		return User{}, false, ErrInvalidCode
	}
	t, err := s.store.GetActiveLoginToken(ctx, addr)
	if errors.Is(err, store.ErrNotFound) {
		return User{}, false, ErrInvalidCode
	}
	if err != nil {
		return User{}, false, err
	}
	if t.Attempts >= maxCodeAttempts {
		return User{}, false, ErrInvalidCode
	}
	if subtle.ConstantTimeCompare(hashCode(t.TokenHash, code), t.CodeHash) != 1 {
		if _, err := s.store.AddLoginTokenAttempt(ctx, t.ID); err != nil {
			return User{}, false, err
		}
		return User{}, false, ErrInvalidCode
	}
	addr, err = s.store.ConsumeLoginTokenByID(ctx, t.ID)
	if errors.Is(err, store.ErrNotFound) { // used or expired in the meantime
		return User{}, false, ErrInvalidCode
	}
	if err != nil {
		return User{}, false, err
	}
	return s.signInEmail(ctx, addr)
}

// signInEmail starts a session for the account with a proven address,
// creating the account if there is none.
func (s *Service) signInEmail(ctx context.Context, addr string) (User, bool, error) {
	created := false
	u, err := s.store.GetUserByEmail(ctx, addr)
	if errors.Is(err, store.ErrNotFound) {
		u, err = s.store.CreateUser(ctx, addr)
		created = err == nil
		if errors.Is(err, store.ErrEmailTaken) { // created by a concurrent sign-in
			u, err = s.store.GetUserByEmail(ctx, addr)
		}
	}
	if err != nil {
		return User{}, false, err
	}
	return u, created, s.startSession(ctx, u)
}

// loginLink is the web app's verify page with the token, and the
// redirect if it is a safe path.
func (s *Service) loginLink(token, redirect string) string {
	q := url.Values{"token": {token}}
	if safePath(redirect) {
		q.Set("redirect", redirect)
	}
	return s.verifyURL + "?" + q.Encode()
}

// safePath allows only a path on the same site: "/links", not
// "//evil.example" or "https://evil.example".
func safePath(p string) bool {
	return len(p) <= 512 && strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") && !strings.Contains(p, `\`)
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func hashCode(tokenHash []byte, code string) []byte {
	h := sha256.New()
	h.Write(tokenHash)
	h.Write([]byte(code))
	return h.Sum(nil)
}

func sixDigits() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("auth: sign-in code: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
