package auth

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"
)

// SessionCookieName is the cookie that carries the session token.
const SessionCookieName = "tern_session"

// Keys in the session data.
const (
	keyUserID         = "user_id"
	keySessionVersion = "session_version"
	keyOAuthProvider  = "oauth_provider"
	keyOAuthState     = "oauth_state"
	keyOAuthSession   = "oauth_session"
)

// SessionConfig tunes sessions.
type SessionConfig struct {
	// Lifetime is the longest a session lasts, however active.
	Lifetime time.Duration
	// IdleTimeout ends a session that has not been used for this long.
	IdleTimeout time.Duration
	// Secure sends the cookie over HTTPS only. Must be true in
	// production; false only for local http://.
	Secure bool
}

// NewSessions returns a session manager that keeps sessions in st, such
// as pgxstore.New(pool) for the sessions table.
func NewSessions(st scs.Store, cfg SessionConfig) *scs.SessionManager {
	m := scs.New()
	m.Store = st
	m.Lifetime = cfg.Lifetime
	m.IdleTimeout = cfg.IdleTimeout
	m.Cookie.Name = SessionCookieName
	m.Cookie.Path = "/"
	m.Cookie.HttpOnly = true // JavaScript cannot read it, so XSS cannot steal it
	m.Cookie.Secure = cfg.Secure
	// Lax: sent on normal navigation to Tern (needed for the OAuth
	// callback), not on cross-site form posts or fetches.
	m.Cookie.SameSite = http.SameSiteLaxMode
	m.Cookie.Persist = true
	return m
}

// startSession logs u in on the current session. The token is replaced
// first, so a token an attacker planted before login (session fixation)
// never becomes a logged-in session.
func (s *Service) startSession(ctx context.Context, u User) error {
	if err := s.sessions.RenewToken(ctx); err != nil {
		return fmt.Errorf("auth: renew session token: %w", err)
	}
	s.sessions.Put(ctx, keyUserID, u.ID)
	s.sessions.Put(ctx, keySessionVersion, int(u.SessionVersion))
	return nil
}
