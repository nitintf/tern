package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httplog/v3"

	"github.com/nitintf/tern/internal/httpx"
)

const maxBodyBytes = 4 << 10

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID          int64     `json:"id"`
	Email       string    `json:"email"`
	HasPassword bool      `json:"has_password"`
	CreatedAt   time.Time `json:"created_at"`
}

func toUserResponse(u User) userResponse {
	return userResponse{ID: u.ID, Email: u.Email, HasPassword: u.HasPassword(), CreatedAt: u.CreatedAt}
}

// Mount adds the /auth routes to r:
//
//	POST /auth/signup                 create an account and log in
//	POST /auth/login                  log in with email and password
//	POST /auth/logout                 end this session
//	POST /auth/logout-all             end every session of the user
//	GET  /auth/me                     the logged-in user
//	GET  /auth/{provider}/login       start "log in with Google / GitHub"
//	GET  /auth/{provider}/callback    the provider redirects back here
//
// It applies Middleware itself, so r needs nothing extra.
func (s *Service) Mount(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Use(s.Middleware)

		attempts := r.With()
		if s.rateLimit > 0 {
			// Slows down password guessing from one IP. Argon2id makes each
			// guess slow too.
			attempts = r.With(httpx.RateLimit(s.rateLimit, time.Minute))
		}
		attempts.Post("/signup", s.handleSignup)
		attempts.Post("/login", s.handleLogin)
		attempts.Get("/{provider}/login", s.handleOAuthBegin)
		attempts.Get("/{provider}/callback", s.handleOAuthCallback)

		r.Post("/logout", s.handleLogout)
		r.With(RequireUser).Post("/logout-all", s.handleLogoutAll)
		r.With(RequireUser).Get("/me", s.handleMe)
	})
}

func (s *Service) handleSignup(w http.ResponseWriter, r *http.Request) {
	var req credentials
	if !httpx.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}
	u, err := s.Signup(r.Context(), req.Email, req.Password)
	switch {
	case errors.Is(err, ErrInvalidEmail):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_email", err.Error())
	case errors.Is(err, ErrWeakPassword):
		httpx.WriteError(w, http.StatusBadRequest, "weak_password", err.Error())
	case errors.Is(err, ErrEmailTaken):
		// Telling the caller lets them probe which emails have accounts.
		// Signup cannot avoid it without email verification; the rate
		// limit keeps probing slow.
		httpx.WriteError(w, http.StatusConflict, "email_taken", "an account with this email already exists")
	case err != nil:
		s.serverError(w, r, err)
	default:
		httplog.SetAttrs(r.Context(), slog.Int64("user.id", u.ID))
		httpx.WriteJSON(w, http.StatusCreated, toUserResponse(u))
	}
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req credentials
	if !httpx.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}
	u, err := s.Login(r.Context(), req.Email, req.Password)
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
	case err != nil:
		s.serverError(w, r, err)
	default:
		httplog.SetAttrs(r.Context(), slog.Int64("user.id", u.ID))
		httpx.WriteJSON(w, http.StatusOK, toUserResponse(u))
	}
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.Logout(r.Context()); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context()) // RequireUser ran
	if err := s.LogoutEverywhere(r.Context(), u); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	httpx.WriteJSON(w, http.StatusOK, toUserResponse(u))
}

func (s *Service) handleOAuthBegin(w http.ResponseWriter, r *http.Request) {
	p, ok := s.provider(chi.URLParam(r, "provider"))
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "unknown_provider", "no such login provider")
		return
	}
	authURL, err := s.beginOAuth(r.Context(), p)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Service) handleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	p, ok := s.provider(chi.URLParam(r, "provider"))
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "unknown_provider", "no such login provider")
		return
	}
	if r.URL.Query().Get("error") != "" { // the user pressed Cancel at the provider
		s.oauthErrorRedirect(w, r, "cancelled")
		return
	}
	u, err := s.finishOAuth(r.Context(), p, r.URL.Query())
	switch {
	case errors.Is(err, errOAuthState):
		s.oauthErrorRedirect(w, r, "expired")
	case errors.Is(err, ErrAccountExists):
		s.oauthErrorRedirect(w, r, "account_exists")
	case errors.Is(err, ErrNoEmail), errors.Is(err, ErrInvalidEmail):
		s.oauthErrorRedirect(w, r, "no_email")
	case err != nil:
		_ = httplog.SetError(r.Context(), err)
		s.oauthErrorRedirect(w, r, "failed")
	default:
		httplog.SetAttrs(r.Context(), slog.Int64("user.id", u.ID), slog.String("auth.provider", p.Name()))
		http.Redirect(w, r, s.successURL, http.StatusFound)
	}
}

func (s *Service) serverError(w http.ResponseWriter, r *http.Request, err error) {
	_ = httplog.SetError(r.Context(), err)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}
