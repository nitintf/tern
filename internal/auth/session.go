package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/nitintf/tern/internal/store"
)

// SessionCookieName is the cookie that carries the session token.
const SessionCookieName = "tern_session"

// Keys in the session data.
const (
	keyUserID         = "user_id"
	keySessionID      = "session_id"
	keySessionVersion = "session_version"
	keyOAuthLinkUser  = "oauth_link_user"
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

// Session is one signed-in device, as the user sees it in their list.
// Its ID is random and safe to show: it is not the cookie token, so it
// cannot be used to sign in.
type Session struct {
	ID         string
	UserID     int64
	UserAgent  string // as the browser sent it, cut to maxUserAgent bytes
	IP         string // the client IP when the session started
	CreatedAt  time.Time
	LastSeenAt time.Time // updated at most once a minute
	ExpiresAt  time.Time // the end of its absolute lifetime
}

const maxUserAgent = 512

// client is what the middleware learns about the browser, kept for the
// session record startSession writes.
type client struct{ userAgent, ip string }

type clientKey struct{}

func withClient(r *http.Request) context.Context {
	ua := r.UserAgent()
	if len(ua) > maxUserAgent {
		ua = ua[:maxUserAgent]
	}
	// The IP from httpx's ClientIP middleware, which only trusts
	// X-Forwarded-For from configured proxies.
	return context.WithValue(r.Context(), clientKey{}, client{userAgent: ua, ip: middleware.GetClientIP(r.Context())})
}

// startSession logs u in on the current session. The token is replaced
// first, so a token an attacker planted before login (session fixation)
// never becomes a logged-in session. It also records the session, which
// is what lets the user see it in their list and sign it out.
func (s *Service) startSession(ctx context.Context, u User) error {
	if err := s.sessions.RenewToken(ctx); err != nil {
		return fmt.Errorf("auth: renew session token: %w", err)
	}
	c, _ := ctx.Value(clientKey{}).(client)
	rec := Session{
		ID:        rand.Text(),
		UserID:    u.ID,
		UserAgent: c.userAgent,
		IP:        c.ip,
		ExpiresAt: time.Now().Add(s.sessions.Lifetime),
	}
	if err := s.store.CreateSession(ctx, rec); err != nil {
		return err
	}
	s.sessions.Put(ctx, keyUserID, u.ID)
	s.sessions.Put(ctx, keySessionID, rec.ID)
	s.sessions.Put(ctx, keySessionVersion, int(u.SessionVersion))
	return nil
}

// currentSessionID is the ID of the request's session record, or "".
func (s *Service) currentSessionID(ctx context.Context) string {
	return s.sessions.GetString(ctx, keySessionID)
}

// Sessions returns u's signed-in sessions, most recently used first.
func (s *Service) Sessions(ctx context.Context, u User) ([]Session, error) {
	var idleCutoff time.Time // zero: no idle timeout
	if s.sessions.IdleTimeout > 0 {
		idleCutoff = time.Now().Add(-s.sessions.IdleTimeout)
	}
	return s.store.ListSessions(ctx, u.ID, idleCutoff)
}

// ErrSessionNotFound means u has no session with that ID.
var ErrSessionNotFound = errors.New("auth: no such session")

// RevokeSession signs out one of u's sessions. Revoking the current one
// is the same as Logout.
func (s *Service) RevokeSession(ctx context.Context, u User, id string) error {
	if id == s.currentSessionID(ctx) {
		return s.Logout(ctx)
	}
	err := s.store.DeleteSession(ctx, u.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return ErrSessionNotFound
	}
	return err
}
