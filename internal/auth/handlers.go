package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httplog/v3"
	"github.com/markbates/goth"

	"github.com/nitintf/tern/internal/httpx"
)

const maxBodyBytes = 4 << 10

type userResponse struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

func toUserResponse(u User) userResponse {
	return userResponse{ID: u.ID, Email: u.Email, CreatedAt: u.CreatedAt}
}

// Mount adds the /auth routes to r:
//
//	POST /auth/email/start            email a sign-in link and code
//	POST /auth/email/verify           sign in with the link's token, or email and code
//	POST /auth/logout                 end this session
//	POST /auth/logout-all             end every session of the user
//	GET  /auth/me                     the logged-in user
//	GET  /auth/{provider}/login       start "log in with Google / GitHub"
//	GET  /auth/{provider}/connect     start linking a provider to this account
//	GET  /auth/{provider}/callback    the provider redirects back here
//	GET  /auth/sessions               the user's signed-in devices
//	DELETE /auth/sessions/{id}        sign one of them out
//	GET  /auth/connections            providers, and which are linked
//	DELETE /auth/connections/{provider}  unlink a provider
//
// It applies Middleware itself, so r needs nothing extra.
func (s *Service) Mount(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Use(s.Middleware)

		attempts := r.With()
		if s.rateLimit > 0 {
			// Slows down code guessing and email sending from one IP;
			// magic.go also limits both per address.
			attempts = r.With(httpx.RateLimit(s.rateLimit, time.Minute))
		}
		attempts.Post("/email/start", s.handleEmailStart)
		attempts.Post("/email/verify", s.handleEmailVerify)
		attempts.Get("/{provider}/login", s.handleOAuthBegin)
		attempts.Get("/{provider}/callback", s.handleOAuthCallback)
		attempts.With(RequireUser).Get("/{provider}/connect", s.handleOAuthConnect)

		r.Post("/logout", s.handleLogout)
		r.With(RequireUser).Post("/logout-all", s.handleLogoutAll)
		r.With(RequireUser).Get("/me", s.handleMe)
		r.With(RequireUser).Get("/sessions", s.handleSessions)
		r.With(RequireUser).Delete("/sessions/{id}", s.handleRevokeSession)
		r.With(RequireUser).Get("/connections", s.handleConnections)
		r.With(RequireUser).Delete("/connections/{provider}", s.handleDisconnect)
	})
}

type startRequest struct {
	Email    string `json:"email"`
	Redirect string `json:"redirect"`
}

func (s *Service) handleEmailStart(w http.ResponseWriter, r *http.Request) {
	var req startRequest
	if !httpx.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}
	err := s.StartEmailLogin(r.Context(), req.Email, req.Redirect)
	switch {
	case errors.Is(err, ErrInvalidEmail):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_email", err.Error())
	case errors.Is(err, ErrTooManyEmails):
		httpx.WriteError(w, http.StatusTooManyRequests, "too_many_emails",
			"too many sign-in emails to this address; wait an hour or use the last one")
	case err != nil:
		s.serverError(w, r, err)
	default:
		w.WriteHeader(http.StatusAccepted)
	}
}

// verifyRequest holds a link's token, or an email and code.
type verifyRequest struct {
	Token string `json:"token"`
	Email string `json:"email"`
	Code  string `json:"code"`
}

func (s *Service) handleEmailVerify(w http.ResponseWriter, r *http.Request) {
	var req verifyRequest
	if !httpx.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}
	var (
		u       User
		created bool
		err     error
	)
	if req.Token != "" {
		u, created, err = s.VerifyEmailLink(r.Context(), req.Token)
	} else {
		u, created, err = s.VerifyEmailCode(r.Context(), req.Email, req.Code)
	}
	switch {
	case errors.Is(err, ErrInvalidLink):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_link", "this sign-in link is invalid, used or expired")
	case errors.Is(err, ErrInvalidCode):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_code", "this code is wrong or expired")
	case err != nil:
		s.serverError(w, r, err)
	default:
		httplog.SetAttrs(r.Context(), slog.Int64("user.id", u.ID), slog.Bool("auth.created", created))
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		httpx.WriteJSON(w, status, toUserResponse(u))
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
	authURL, err := s.beginOAuth(r.Context(), p, 0)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

// handleOAuthConnect starts linking a provider to the signed-in account.
// It is a GET because the browser navigates to it, like login. The
// provider sends the browser back to the callback, which sees the link
// request in the session.
func (s *Service) handleOAuthConnect(w http.ResponseWriter, r *http.Request) {
	p, ok := s.provider(chi.URLParam(r, "provider"))
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "unknown_provider", "no such login provider")
		return
	}
	u, _ := UserFrom(r.Context())
	authURL, err := s.beginOAuth(r.Context(), p, u.ID)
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
	if linkTo, _ := s.sessions.Pop(r.Context(), keyOAuthLinkUser).(int64); linkTo != 0 {
		s.finishConnect(w, r, p, linkTo)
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

// finishConnect ends a connect flow on the settings page, with
// ?connected=<provider> or ?connect_error=<code>.
func (s *Service) finishConnect(w http.ResponseWriter, r *http.Request, p goth.Provider, linkTo int64) {
	fail := func(code string) { redirectWith(w, r, s.connectURL, "connect_error", code) }
	u, ok := UserFrom(r.Context())
	if !ok || u.ID != linkTo {
		// Signed out, or signed in as someone else, since it started.
		fail("expired")
		return
	}
	if r.URL.Query().Get("error") != "" {
		fail("cancelled")
		return
	}
	gu, err := s.exchangeOAuth(r.Context(), p, r.URL.Query())
	if err == nil {
		err = s.connectIdentity(r.Context(), u, p.Name(), gu)
	}
	switch {
	case errors.Is(err, errOAuthState):
		fail("expired")
	case errors.Is(err, ErrIdentityTaken):
		fail("identity_taken")
	case errors.Is(err, ErrAlreadyConnected):
		fail("already_connected")
	case err != nil:
		_ = httplog.SetError(r.Context(), err)
		fail("failed")
	default:
		httplog.SetAttrs(r.Context(), slog.Int64("user.id", u.ID), slog.String("auth.provider", p.Name()))
		redirectWith(w, r, s.connectURL, "connected", p.Name())
	}
}

type sessionResponse struct {
	ID         string    `json:"id"`
	UserAgent  string    `json:"user_agent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	Current    bool      `json:"current"`
}

func (s *Service) handleSessions(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	list, err := s.Sessions(r.Context(), u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	current := s.currentSessionID(r.Context())
	out := make([]sessionResponse, len(list))
	for i, x := range list {
		out[i] = sessionResponse{
			ID: x.ID, UserAgent: x.UserAgent, IP: x.IP,
			CreatedAt: x.CreatedAt, LastSeenAt: x.LastSeenAt, Current: x.ID == current,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (s *Service) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	err := s.RevokeSession(r.Context(), u, chi.URLParam(r, "id"))
	switch {
	case errors.Is(err, ErrSessionNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "no such session")
	case err != nil:
		s.serverError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

type connectionResponse struct {
	Provider    string     `json:"provider"`
	Enabled     bool       `json:"enabled"`
	ConnectedAt *time.Time `json:"connected_at"`
}

func (s *Service) handleConnections(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	list, err := s.Connections(r.Context(), u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out := make([]connectionResponse, len(list))
	for i, c := range list {
		out[i] = connectionResponse(c)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"connections": out})
}

func (s *Service) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	err := s.Disconnect(r.Context(), u, chi.URLParam(r, "provider"))
	switch {
	case errors.Is(err, ErrNotConnected):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "this provider is not connected")
	case err != nil:
		s.serverError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Service) serverError(w http.ResponseWriter, r *http.Request, err error) {
	_ = httplog.SetError(r.Context(), err)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}
