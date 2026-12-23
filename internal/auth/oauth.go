package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/markbates/goth"
	"github.com/markbates/goth/providers/github"
	"github.com/markbates/goth/providers/google"

	"github.com/nitintf/tern/internal/store"
)

// OAuthConfig holds the OAuth apps registered with each provider. A
// provider whose client ID is empty is turned off.
type OAuthConfig struct {
	// CallbackBaseURL is the API's public address, such as
	// https://api.tern.example. Each provider redirects back to
	// CallbackBaseURL + /auth/{provider}/callback, which must match the
	// callback URL registered with the provider exactly.
	CallbackBaseURL string

	GoogleClientID, GoogleClientSecret string
	GitHubClientID, GitHubClientSecret string
}

// NewProviders returns the goth providers turned on in cfg.
func NewProviders(cfg OAuthConfig) []goth.Provider {
	callback := func(name string) string {
		return strings.TrimSuffix(cfg.CallbackBaseURL, "/") + "/auth/" + name + "/callback"
	}
	var ps []goth.Provider
	if cfg.GoogleClientID != "" {
		ps = append(ps, google.New(cfg.GoogleClientID, cfg.GoogleClientSecret, callback("google"), "email"))
	}
	if cfg.GitHubClientID != "" {
		// user:email lets goth read a private primary email.
		ps = append(ps, github.New(cfg.GitHubClientID, cfg.GitHubClientSecret, callback("github"), "user:email"))
	}
	return ps
}

// beginOAuth starts a login with provider p and returns the provider's
// login page URL. The state value and goth's session are kept in our
// session, so the callback can check that it answers this browser's
// login and not one an attacker started (login CSRF).
//
// linkTo is the signed-in user connecting p to their account, or 0 for
// a plain login.
func (s *Service) beginOAuth(ctx context.Context, p goth.Provider, linkTo int64) (string, error) {
	state := rand.Text() // 26 random base32 characters
	sess, err := p.BeginAuth(state)
	if err != nil {
		return "", fmt.Errorf("auth: begin %s login: %w", p.Name(), err)
	}
	authURL, err := sess.GetAuthURL()
	if err != nil {
		return "", fmt.Errorf("auth: %s login URL: %w", p.Name(), err)
	}
	s.sessions.Put(ctx, keyOAuthProvider, p.Name())
	s.sessions.Put(ctx, keyOAuthState, state)
	s.sessions.Put(ctx, keyOAuthSession, sess.Marshal())
	if linkTo != 0 {
		s.sessions.Put(ctx, keyOAuthLinkUser, linkTo)
	} else {
		s.sessions.Remove(ctx, keyOAuthLinkUser)
	}
	return authURL, nil
}

// errOAuthState means the callback does not match a login this browser
// started: a stale tab, a replayed link, or a forged request.
var errOAuthState = errors.New("auth: OAuth state does not match")

// exchangeOAuth handles the provider's redirect back: it checks the
// state, swaps the code for a token, and fetches the user's profile.
func (s *Service) exchangeOAuth(ctx context.Context, p goth.Provider, query url.Values) (goth.User, error) {
	// Pop: each state works once.
	wantProvider := s.sessions.PopString(ctx, keyOAuthProvider)
	wantState := s.sessions.PopString(ctx, keyOAuthState)
	raw := s.sessions.PopString(ctx, keyOAuthSession)
	gotState := query.Get("state")
	if wantProvider != p.Name() || wantState == "" ||
		subtle.ConstantTimeCompare([]byte(gotState), []byte(wantState)) != 1 {
		return goth.User{}, errOAuthState
	}

	sess, err := p.UnmarshalSession(raw)
	if err != nil {
		return goth.User{}, fmt.Errorf("auth: read %s session: %w", p.Name(), err)
	}
	if _, err := sess.Authorize(p, query); err != nil {
		return goth.User{}, fmt.Errorf("auth: %s code exchange: %w", p.Name(), err)
	}
	gu, err := p.FetchUser(sess)
	if err != nil {
		return goth.User{}, fmt.Errorf("auth: fetch %s user: %w", p.Name(), err)
	}
	return gu, nil
}

// finishOAuth logs the account matching the provider login in, creating
// it on first login.
func (s *Service) finishOAuth(ctx context.Context, p goth.Provider, query url.Values) (User, error) {
	gu, err := s.exchangeOAuth(ctx, p, query)
	if err != nil {
		return User{}, err
	}
	u, err := s.findOrCreateOAuthUser(ctx, p.Name(), gu)
	if err != nil {
		return User{}, err
	}
	return u, s.startSession(ctx, u)
}

func (s *Service) findOrCreateOAuthUser(ctx context.Context, provider string, gu goth.User) (User, error) {
	if gu.UserID == "" {
		return User{}, fmt.Errorf("auth: %s returned no user ID", provider)
	}
	// The provider's user ID is the stable key. Emails can change.
	u, err := s.store.GetUserByIdentity(ctx, provider, gu.UserID)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return User{}, err
	}

	if gu.Email == "" {
		return User{}, ErrNoEmail
	}
	email, err := NormalizeEmail(gu.Email)
	if err != nil {
		return User{}, err
	}
	u, err = s.store.CreateUserWithIdentity(ctx, email, provider, gu.UserID)
	if errors.Is(err, store.ErrEmailTaken) {
		// Linking this login to the existing account automatically would
		// let anyone who controls an account at the provider with that
		// email take the Tern account over. The user signs in the usual
		// way and connects the provider from settings (connect.go).
		return User{}, ErrAccountExists
	}
	return u, err
}

func (s *Service) provider(name string) (goth.Provider, bool) {
	p, ok := s.providers[name]
	return p, ok
}

// oauthErrorRedirect sends the browser to the success page with an error
// code, since an OAuth callback is a browser navigation, not an API call.
func (s *Service) oauthErrorRedirect(w http.ResponseWriter, r *http.Request, code string) {
	redirectWith(w, r, s.successURL, "auth_error", code)
}

// redirectWith redirects to target with key=value added to its query.
func redirectWith(w http.ResponseWriter, r *http.Request, target, key, value string) {
	u, err := url.Parse(target)
	if err != nil {
		http.Error(w, "login failed", http.StatusBadRequest)
		return
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}
