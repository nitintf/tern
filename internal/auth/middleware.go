package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/httplog/v3"

	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/store"
)

type ctxKey struct{}

// WithUser returns a copy of ctx carrying u. The middleware calls it;
// tests can too.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// UserFrom returns the logged-in user, if there is one.
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// Middleware loads the session from its cookie and, if it is logged in,
// the user, which handlers read with UserFrom. It must wrap every route
// that uses sessions.
//
// It also blocks cross-site request forgery: a browser sends the session
// cookie with any request to Tern, even one a malicious page triggers,
// so unsafe requests (POST, DELETE, ...) from other origins are refused
// with 403 before the session is loaded.
func (s *Service) Middleware(next http.Handler) http.Handler {
	withClientInfo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.loadUser(next).ServeHTTP(w, r.WithContext(withClient(r)))
	})
	return s.csrf.Handler(s.sessions.LoadAndSave(withClientInfo))
}

func (s *Service) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := s.sessions.GetInt64(ctx, keyUserID)
		if id == 0 {
			next.ServeHTTP(w, r) // anonymous
			return
		}
		sid := s.currentSessionID(ctx)
		if sid == "" {
			// Started before sessions were recorded; sign in again.
			_ = s.sessions.Destroy(ctx)
			next.ServeHTTP(w, r)
			return
		}
		u, err := s.store.GetSessionUser(ctx, sid, id)
		switch {
		case errors.Is(err, store.ErrNotFound):
			// Signed out from another device, expired, or the account
			// was deleted.
			_ = s.sessions.Destroy(ctx)
			next.ServeHTTP(w, r)
			return
		case err != nil:
			_ = httplog.SetError(ctx, err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
			return
		}
		if s.sessions.GetInt(ctx, keySessionVersion) != int(u.SessionVersion) {
			// The user logged out everywhere since this session started.
			_ = s.sessions.Destroy(ctx)
			next.ServeHTTP(w, r)
			return
		}
		httplog.SetAttrs(ctx, slog.Int64("user.id", u.ID))
		next.ServeHTTP(w, r.WithContext(WithUser(ctx, u)))
	})
}

// RequireUser answers 401 unless the request is logged in. It must run
// after Middleware.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserFrom(r.Context()); !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthenticated", "log in first")
			return
		}
		next.ServeHTTP(w, r)
	})
}
