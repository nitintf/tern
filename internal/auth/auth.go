// Package auth is Tern's account system: sign in with a link or code sent
// by email, or through OAuth providers (Google, GitHub), and server-side
// sessions. There are no passwords.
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
//	magic.go       sign-in by email link or code
//	session.go     session cookie settings, starting, listing and ending sessions
//	middleware.go  loading the user for each request, RequireUser
//	handlers.go    the /auth HTTP routes
//	oauth.go       "log in with Google / GitHub", through goth
//	connect.go     linking and unlinking providers on a signed-in account
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/markbates/goth"

	"github.com/nitintf/tern/internal/store"
)

var (
	// ErrInvalidEmail means an email address is malformed.
	ErrInvalidEmail = errors.New("auth: invalid email")
	// ErrAccountExists means an OAuth login's email belongs to an account
	// that has not linked that provider. The user must log in the usual
	// way (by email) and connects the provider from settings; accounts are
	// never merged automatically.
	ErrAccountExists = errors.New("auth: an account with this email already exists")
	// ErrNoEmail means an OAuth provider returned no email address.
	ErrNoEmail = errors.New("auth: provider returned no email")
)

// Store is what the Service needs from storage. *postgres.Store
// implements it. Lookups return store.ErrNotFound, and creating a user
// with a used email returns store.ErrEmailTaken.
type Store interface {
	CreateUser(ctx context.Context, email string) (User, error)
	CreateUserWithIdentity(ctx context.Context, email, provider, providerUserID string) (User, error)
	GetUserByID(ctx context.Context, id int64) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByIdentity(ctx context.Context, provider, providerUserID string) (User, error)
	BumpSessionVersion(ctx context.Context, userID int64) (int32, error)

	// Session records. GetSessionUser returns store.ErrNotFound once the
	// session is deleted or expired; DeleteSession, if it is not the
	// user's.
	CreateSession(ctx context.Context, sess Session) error
	GetSessionUser(ctx context.Context, sessionID string, userID int64) (User, error)
	ListSessions(ctx context.Context, userID int64, idleCutoff time.Time) ([]Session, error)
	DeleteSession(ctx context.Context, userID int64, sessionID string) error
	DeleteUserSessions(ctx context.Context, userID int64) error

	// Provider logins on an account. CreateIdentity returns
	// store.ErrIdentityTaken or store.ErrProviderLinked; DeleteIdentity
	// reports false when there was nothing to delete.
	ListIdentities(ctx context.Context, userID int64) ([]Identity, error)
	CreateIdentity(ctx context.Context, userID int64, provider, providerUserID string) error
	DeleteIdentity(ctx context.Context, userID int64, provider string) (bool, error)

	// Sign-in emails (magic.go). The Consume methods and
	// GetActiveLoginToken return store.ErrNotFound for a token that is
	// unknown, used or expired.
	CreateLoginToken(ctx context.Context, t LoginToken) (int64, error)
	CountLoginTokensSince(ctx context.Context, email string, since time.Time) (int, error)
	ConsumeLoginTokenByHash(ctx context.Context, tokenHash []byte) (string, error)
	GetActiveLoginToken(ctx context.Context, email string) (LoginToken, error)
	ConsumeLoginTokenByID(ctx context.Context, id int64) (string, error)
	AddLoginTokenAttempt(ctx context.Context, id int64) (int, error)
}

// Config is what New needs.
type Config struct {
	Store    Store
	Sessions *scs.SessionManager // from NewSessions
	Log      *slog.Logger
	// Mailer sends sign-in emails, from email.New.
	Mailer Mailer

	// Providers are the OAuth providers users can log in with, from
	// NewProviders. Empty turns OAuth login off.
	Providers []goth.Provider
	// SuccessURL is where the browser goes after an OAuth login.
	SuccessURL string
	// VerifyURL is the web app page a sign-in link opens, which sends the
	// token to POST /auth/email/verify. Empty means SuccessURL's origin
	// plus /verify.
	VerifyURL string
	// ConnectURL is where the browser goes after connecting a provider
	// to a signed-in account. Empty means SuccessURL's origin plus
	// /settings, the dashboard's settings page.
	ConnectURL string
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
	mailer     Mailer
	providers  map[string]goth.Provider
	order      []string // provider names in the order configured
	successURL string
	connectURL string
	verifyURL  string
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
	order := make([]string, 0, len(cfg.Providers))
	for _, p := range cfg.Providers {
		providers[p.Name()] = p
		order = append(order, p.Name())
	}
	successURL := cfg.SuccessURL
	if successURL == "" {
		successURL = "/"
	}
	app, err := url.Parse(successURL)
	if err != nil {
		return nil, fmt.Errorf("auth: success URL %q: %w", successURL, err)
	}
	onApp := func(path string) string { return (&url.URL{Scheme: app.Scheme, Host: app.Host, Path: path}).String() }
	connectURL := cfg.ConnectURL
	if connectURL == "" {
		connectURL = onApp("/settings")
	}
	verifyURL := cfg.VerifyURL
	if verifyURL == "" {
		verifyURL = onApp("/verify")
	}
	if cfg.Mailer == nil {
		return nil, errors.New("auth: a Mailer is required")
	}
	return &Service{
		store:      cfg.Store,
		sessions:   cfg.Sessions,
		log:        cfg.Log,
		mailer:     cfg.Mailer,
		providers:  providers,
		order:      order,
		successURL: successURL,
		connectURL: connectURL,
		verifyURL:  verifyURL,
		rateLimit:  cfg.LoginRateLimit,
		csrf:       csrf,
	}, nil
}

// Logout ends the current session.
func (s *Service) Logout(ctx context.Context) error {
	if u, ok := UserFrom(ctx); ok {
		if sid := s.currentSessionID(ctx); sid != "" {
			if err := s.store.DeleteSession(ctx, u.ID, sid); err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
	}
	return s.sessions.Destroy(ctx)
}

// LogoutEverywhere ends every session of u, on every device, including
// the current one.
func (s *Service) LogoutEverywhere(ctx context.Context, u User) error {
	if err := s.store.DeleteUserSessions(ctx, u.ID); err != nil {
		return err
	}
	// Also bump the version, so a session whose record somehow survived
	// is refused too.
	if _, err := s.store.BumpSessionVersion(ctx, u.ID); err != nil {
		return err
	}
	return s.sessions.Destroy(ctx)
}
