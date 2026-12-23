// Package auth is Tern's account system: sign up and log in with an email
// and password, log in through OAuth providers (Google, GitHub), and
// server-side sessions.
//
// # Sessions
//
// A session is a random token in an HttpOnly cookie. The session's data
// lives in Postgres (the sessions table, managed by scs), not in the
// cookie. Logging out deletes the row, so it takes effect at once. A JWT
// would stay valid until it expired.
//
// Every session also stores the user's session_version. "Log out
// everywhere" bumps the version in the users table, which invalidates all
// the user's sessions in one statement.
//
// # Files
//
//	auth.go        Service, errors, and what it needs from storage
//	user.go        the User type and email rules
//	password.go    Argon2id hashing and the password policy
//	session.go     session cookie settings, starting and ending sessions
//	middleware.go  loading the user for each request, RequireUser
//	handlers.go    the /auth HTTP routes
//	oauth.go       "log in with Google / GitHub", through goth
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/alexedwards/scs/v2"
	"github.com/markbates/goth"

	"github.com/nitintf/tern/internal/store"
)

var (
	// ErrInvalidEmail means an email address is malformed.
	ErrInvalidEmail = errors.New("auth: invalid email")
	// ErrWeakPassword means a password breaks the password policy.
	ErrWeakPassword = errors.New("auth: password does not meet the policy")
	// ErrEmailTaken means another account already uses the email.
	ErrEmailTaken = errors.New("auth: email already registered")
	// ErrInvalidCredentials means the email or the password is wrong. The
	// two cases are never told apart, so emails cannot be probed.
	ErrInvalidCredentials = errors.New("auth: invalid email or password")
	// ErrAccountExists means an OAuth login's email belongs to an account
	// that has not linked that provider. The user must log in the usual
	// way; accounts are never merged automatically.
	ErrAccountExists = errors.New("auth: an account with this email already exists")
	// ErrNoEmail means an OAuth provider returned no email address.
	ErrNoEmail = errors.New("auth: provider returned no email")
)

// Store is what the Service needs from storage. *postgres.Store
// implements it. Lookups return store.ErrNotFound, and creating a user
// with a used email returns store.ErrEmailTaken.
type Store interface {
	CreateUser(ctx context.Context, email, passwordHash string) (User, error)
	CreateUserWithIdentity(ctx context.Context, email, provider, providerUserID string) (User, error)
	GetUserByID(ctx context.Context, id int64) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByIdentity(ctx context.Context, provider, providerUserID string) (User, error)
	BumpSessionVersion(ctx context.Context, userID int64) (int32, error)
}

// Config is what New needs.
type Config struct {
	Store    Store
	Sessions *scs.SessionManager // from NewSessions
	Log      *slog.Logger

	// Providers are the OAuth providers users can log in with, from
	// NewProviders. Empty turns OAuth login off.
	Providers []goth.Provider
	// SuccessURL is where the browser goes after an OAuth login.
	SuccessURL string
	// LoginRateLimit is how many login and signup attempts one client IP
	// may make per minute. 0 turns the limit off.
	LoginRateLimit int
	// TrustedOrigins are other origins allowed to send unsafe requests
	// with the session cookie, such as the web app at
	// https://app.tern.example. Same-origin requests are always allowed.
	TrustedOrigins []string
}

// Service signs users up and in, and manages their sessions.
type Service struct {
	store      Store
	sessions   *scs.SessionManager
	log        *slog.Logger
	providers  map[string]goth.Provider
	successURL string
	rateLimit  int
	csrf       *http.CrossOriginProtection
}

// New returns a Service. It fails if a trusted origin is malformed.
func New(cfg Config) (*Service, error) {
	csrf := http.NewCrossOriginProtection()
	for _, o := range cfg.TrustedOrigins {
		if err := csrf.AddTrustedOrigin(o); err != nil {
			return nil, fmt.Errorf("auth: trusted origin %q: %w", o, err)
		}
	}
	providers := make(map[string]goth.Provider, len(cfg.Providers))
	for _, p := range cfg.Providers {
		providers[p.Name()] = p
	}
	successURL := cfg.SuccessURL
	if successURL == "" {
		successURL = "/"
	}
	return &Service{
		store:      cfg.Store,
		sessions:   cfg.Sessions,
		log:        cfg.Log,
		providers:  providers,
		successURL: successURL,
		rateLimit:  cfg.LoginRateLimit,
		csrf:       csrf,
	}, nil
}

// Signup creates an account with an email and password, and logs it in.
func (s *Service) Signup(ctx context.Context, email, password string) (User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	if err := checkPasswordPolicy(password); err != nil {
		return User{}, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	u, err := s.store.CreateUser(ctx, email, hash)
	if errors.Is(err, store.ErrEmailTaken) {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, err
	}
	return u, s.startSession(ctx, u)
}

// Login checks an email and password and starts a session. Every failure
// is ErrInvalidCredentials, and takes about as long as a success, so
// neither the error nor the timing reveals whether the email exists.
func (s *Service) Login(ctx context.Context, email, password string) (User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		burnPasswordCheck(password)
		return User{}, ErrInvalidCredentials
	}
	u, err := s.store.GetUserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) {
		burnPasswordCheck(password)
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, err
	}
	if !u.HasPassword() { // signed up through OAuth only
		burnPasswordCheck(password)
		return User{}, ErrInvalidCredentials
	}
	ok, err := verifyPassword(password, u.PasswordHash)
	if err != nil {
		return User{}, err
	}
	if !ok {
		return User{}, ErrInvalidCredentials
	}
	return u, s.startSession(ctx, u)
}

// Logout ends the current session.
func (s *Service) Logout(ctx context.Context) error {
	return s.sessions.Destroy(ctx)
}

// LogoutEverywhere ends every session of u, on every device, including
// the current one.
func (s *Service) LogoutEverywhere(ctx context.Context, u User) error {
	if _, err := s.store.BumpSessionVersion(ctx, u.ID); err != nil {
		return err
	}
	return s.sessions.Destroy(ctx)
}
