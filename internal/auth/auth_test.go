package auth

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2/memstore"
	"github.com/go-chi/chi/v5"
	"github.com/markbates/goth"
	"golang.org/x/oauth2"

	"github.com/nitintf/tern/internal/store"
)

const goodPassword = "correct horse battery staple"

// memStore is an in-memory Store.
type memStore struct {
	mu         sync.Mutex
	users      map[int64]User
	identities map[string]int64 // "provider/id" -> user ID
}

func newMemStore() *memStore {
	return &memStore{users: map[int64]User{}, identities: map[string]int64{}}
}

func (m *memStore) create(email, hash string) (User, error) {
	for _, u := range m.users {
		if u.Email == email {
			return User{}, store.ErrEmailTaken
		}
	}
	u := User{ID: int64(len(m.users) + 1), Email: email, PasswordHash: hash, SessionVersion: 1, CreatedAt: time.Now()}
	m.users[u.ID] = u
	return u, nil
}

func (m *memStore) CreateUser(_ context.Context, email, hash string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.create(email, hash)
}

func (m *memStore) CreateUserWithIdentity(_ context.Context, email, provider, id string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, err := m.create(email, "")
	if err == nil {
		m.identities[provider+"/"+id] = u.ID
	}
	return u, err
}

func (m *memStore) GetUserByID(_ context.Context, id int64) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return User{}, store.ErrNotFound
	}
	return u, nil
}

func (m *memStore) GetUserByEmail(_ context.Context, email string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.Email == email {
			return u, nil
		}
	}
	return User{}, store.ErrNotFound
}

func (m *memStore) GetUserByIdentity(ctx context.Context, provider, id string) (User, error) {
	m.mu.Lock()
	uid, ok := m.identities[provider+"/"+id]
	m.mu.Unlock()
	if !ok {
		return User{}, store.ErrNotFound
	}
	return m.GetUserByID(ctx, uid)
}

func (m *memStore) BumpSessionVersion(_ context.Context, id int64) (int32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return 0, store.ErrNotFound
	}
	u.SessionVersion++
	m.users[id] = u
	return u.SessionVersion, nil
}

// fakeProvider is an OAuth provider that hands out a fixed user.
type fakeProvider struct{ user goth.User }

type fakeSession struct {
	State string `json:"state"`
	Code  string `json:"code"`
}

func (p *fakeProvider) Name() string                               { return "fake" }
func (p *fakeProvider) SetName(string)                             {}
func (p *fakeProvider) Debug(bool)                                 {}
func (p *fakeProvider) RefreshTokenAvailable() bool                { return false }
func (p *fakeProvider) RefreshToken(string) (*oauth2.Token, error) { return nil, nil }

func (p *fakeProvider) BeginAuth(state string) (goth.Session, error) {
	return &fakeSession{State: state}, nil
}

func (p *fakeProvider) UnmarshalSession(s string) (goth.Session, error) {
	var sess fakeSession
	return &sess, json.Unmarshal([]byte(s), &sess)
}

func (p *fakeProvider) FetchUser(s goth.Session) (goth.User, error) {
	if s.(*fakeSession).Code == "" {
		return goth.User{}, io.ErrUnexpectedEOF
	}
	return p.user, nil
}

func (s *fakeSession) GetAuthURL() (string, error) {
	return "https://provider.example/login?state=" + url.QueryEscape(s.State), nil
}

func (s *fakeSession) Marshal() string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (s *fakeSession) Authorize(_ goth.Provider, params goth.Params) (string, error) {
	s.Code = params.Get("code")
	return "token", nil
}

type testEnv struct {
	srv      *httptest.Server
	store    *memStore
	provider *fakeProvider
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	st := newMemStore()
	p := &fakeProvider{user: goth.User{UserID: "gh-42", Email: "Octo@Example.com"}}
	svc, err := New(Config{
		Store:      st,
		Sessions:   NewSessions(memstore.New(), SessionConfig{Lifetime: time.Hour, IdleTimeout: time.Hour}),
		Log:        slog.New(slog.DiscardHandler),
		Providers:  []goth.Provider{p},
		SuccessURL: "/done",
	})
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	svc.Mount(r)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return &testEnv{srv: srv, store: st, provider: p}
}

// client returns a browser-like client: it keeps cookies and does not
// follow redirects, so tests can look at them.
func (e *testEnv) client(t *testing.T) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// reply is a response with its body already read and closed.
type reply struct {
	status int
	header http.Header
	body   []byte
}

func (e *testEnv) send(t *testing.T, c *http.Client, method, path, body string, headers ...string) reply {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, e.srv.URL+path, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return reply{status: resp.StatusCode, header: resp.Header, body: b}
}

func creds(email, password string) string {
	b, _ := json.Marshal(credentials{Email: email, Password: password})
	return string(b)
}

func sessionCookie(t *testing.T, c *http.Client, base string) string {
	t.Helper()
	u, _ := url.Parse(base)
	for _, ck := range c.Jar.Cookies(u) {
		if ck.Name == SessionCookieName {
			return ck.Value
		}
	}
	return ""
}

func TestSignupLogsIn(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	resp := e.send(t, c, http.MethodPost, "/auth/signup", creds(" Ann@Example.COM ", goodPassword))
	if resp.status != http.StatusCreated {
		t.Fatalf("signup status = %d", resp.status)
	}
	var got userResponse
	_ = json.Unmarshal(resp.body, &got)
	if got.Email != "ann@example.com" || !got.HasPassword {
		t.Errorf("signup response = %+v", got)
	}
	if !strings.HasPrefix(e.store.users[got.ID].PasswordHash, "$argon2id$") {
		t.Errorf("stored hash = %q, want an Argon2id hash", e.store.users[got.ID].PasswordHash)
	}
	if resp := e.send(t, c, http.MethodGet, "/auth/me", ""); resp.status != http.StatusOK {
		t.Errorf("/auth/me after signup = %d, want 200", resp.status)
	}
}

func TestSignupRefusals(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	e.send(t, c, http.MethodPost, "/auth/signup", creds("ann@example.com", goodPassword))

	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"short password", creds("bob@example.com", "short"), http.StatusBadRequest},
		{"bad email", creds("not-an-email", goodPassword), http.StatusBadRequest},
		{"email taken, other case", creds("ANN@example.com", goodPassword), http.StatusConflict},
		{"unknown field", `{"email":"x@example.com","password":"` + goodPassword + `","admin":true}`, http.StatusBadRequest},
	} {
		if resp := e.send(t, e.client(t), http.MethodPost, "/auth/signup", tc.body); resp.status != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, resp.status, tc.want)
		}
	}
}

func TestLogin(t *testing.T) {
	e := newTestEnv(t)
	e.send(t, e.client(t), http.MethodPost, "/auth/signup", creds("ann@example.com", goodPassword))

	for _, tc := range []struct{ name, email, password string }{
		{"wrong password", "ann@example.com", "wrong horse battery staple"},
		{"unknown email", "nobody@example.com", goodPassword},
		{"malformed email", "nobody", goodPassword},
	} {
		resp := e.send(t, e.client(t), http.MethodPost, "/auth/login", creds(tc.email, tc.password))
		if resp.status != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", tc.name, resp.status)
		}
	}

	c := e.client(t)
	// Get a session before logging in, like a visitor who browsed first.
	e.send(t, c, http.MethodGet, "/auth/fake/login", "")
	before := sessionCookie(t, c, e.srv.URL)
	if resp := e.send(t, c, http.MethodPost, "/auth/login", creds("ANN@example.com", goodPassword)); resp.status != http.StatusOK {
		t.Fatalf("login status = %d", resp.status)
	}
	if after := sessionCookie(t, c, e.srv.URL); before == "" || after == before {
		t.Errorf("session token was not replaced at login (before %q, after %q)", before, after)
	}
}

func TestLogout(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	e.send(t, c, http.MethodPost, "/auth/signup", creds("ann@example.com", goodPassword))
	if resp := e.send(t, c, http.MethodPost, "/auth/logout", ""); resp.status != http.StatusNoContent {
		t.Fatalf("logout status = %d", resp.status)
	}
	if resp := e.send(t, c, http.MethodGet, "/auth/me", ""); resp.status != http.StatusUnauthorized {
		t.Errorf("/auth/me after logout = %d, want 401", resp.status)
	}
}

func TestLogoutEverywhere(t *testing.T) {
	e := newTestEnv(t)
	laptop, phone := e.client(t), e.client(t)
	e.send(t, laptop, http.MethodPost, "/auth/signup", creds("ann@example.com", goodPassword))
	e.send(t, phone, http.MethodPost, "/auth/login", creds("ann@example.com", goodPassword))

	if resp := e.send(t, laptop, http.MethodPost, "/auth/logout-all", ""); resp.status != http.StatusNoContent {
		t.Fatalf("logout-all status = %d", resp.status)
	}
	if resp := e.send(t, phone, http.MethodGet, "/auth/me", ""); resp.status != http.StatusUnauthorized {
		t.Errorf("other device after logout-all = %d, want 401", resp.status)
	}
}

func TestCrossSiteRequestsAreRefused(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	resp := e.send(t, c, http.MethodPost, "/auth/signup", creds("ann@example.com", goodPassword),
		"Sec-Fetch-Site", "cross-site")
	if resp.status != http.StatusForbidden {
		t.Errorf("cross-site POST = %d, want 403", resp.status)
	}
	if len(e.store.users) != 0 {
		t.Error("a cross-site request created an account")
	}
}

// oauthLogin runs the provider round trip; tamper may change the
// callback's query, as an attacker would.
func (e *testEnv) oauthLogin(t *testing.T, c *http.Client, tamper func(url.Values)) reply {
	t.Helper()
	resp := e.send(t, c, http.MethodGet, "/auth/fake/login", "")
	if resp.status != http.StatusFound {
		t.Fatalf("begin status = %d", resp.status)
	}
	loc, _ := url.Parse(resp.header.Get("Location"))
	q := url.Values{"state": {loc.Query().Get("state")}, "code": {"abc"}}
	if tamper != nil {
		tamper(q)
	}
	return e.send(t, c, http.MethodGet, "/auth/fake/callback?"+q.Encode(), "")
}

func TestOAuthCreatesAndLogsIn(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	resp := e.oauthLogin(t, c, nil)
	if resp.status != http.StatusFound || resp.header.Get("Location") != "/done" {
		t.Fatalf("callback = %d to %q, want 302 to /done", resp.status, resp.header.Get("Location"))
	}
	if resp := e.send(t, c, http.MethodGet, "/auth/me", ""); resp.status != http.StatusOK {
		t.Fatalf("/auth/me after OAuth = %d", resp.status)
	}

	// A second login finds the same account through the identity.
	e.oauthLogin(t, e.client(t), nil)
	if len(e.store.users) != 1 || e.store.users[1].Email != "octo@example.com" || e.store.users[1].HasPassword() {
		t.Errorf("users = %+v, want one OAuth-only account", e.store.users)
	}
}

func TestOAuthRefusals(t *testing.T) {
	t.Run("forged state", func(t *testing.T) {
		e := newTestEnv(t)
		resp := e.oauthLogin(t, e.client(t), func(q url.Values) { q.Set("state", "attacker") })
		if loc := resp.header.Get("Location"); loc != "/done?auth_error=expired" {
			t.Errorf("Location = %q", loc)
		}
	})
	t.Run("state used twice", func(t *testing.T) {
		e := newTestEnv(t)
		c := e.client(t)
		var state string
		e.oauthLogin(t, c, func(q url.Values) { state = q.Get("state") })
		resp := e.send(t, c, http.MethodGet, "/auth/fake/callback?code=abc&state="+state, "")
		if loc := resp.header.Get("Location"); loc != "/done?auth_error=expired" {
			t.Errorf("replayed callback: Location = %q", loc)
		}
	})
	t.Run("email has a password account", func(t *testing.T) {
		e := newTestEnv(t)
		e.send(t, e.client(t), http.MethodPost, "/auth/signup", creds("octo@example.com", goodPassword))
		resp := e.oauthLogin(t, e.client(t), nil)
		if loc := resp.header.Get("Location"); loc != "/done?auth_error=account_exists" {
			t.Errorf("Location = %q", loc)
		}
	})
	t.Run("unknown provider", func(t *testing.T) {
		e := newTestEnv(t)
		if resp := e.send(t, e.client(t), http.MethodGet, "/auth/nope/login", ""); resp.status != http.StatusNotFound {
			t.Errorf("status = %d, want 404", resp.status)
		}
	})
}

func TestNormalizeEmail(t *testing.T) {
	for raw, want := range map[string]string{
		"  Ann@Example.COM ":      "ann@example.com",
		"a.b+tag@sub.example.org": "a.b+tag@sub.example.org",
		"":                        "",
		"ann":                     "",
		"ann@localhost":           "",
		"Ann <ann@example.com>":   "",
		"ann@example.":            "",
	} {
		got, err := NormalizeEmail(raw)
		if want == "" && err == nil {
			t.Errorf("NormalizeEmail(%q) = %q, want an error", raw, got)
		}
		if want != "" && got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v, want %q", raw, got, err, want)
		}
	}
}

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := hashPassword(goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := verifyPassword(goodPassword, hash); !ok {
		t.Error("the right password did not verify")
	}
	if ok, _ := verifyPassword(goodPassword+"!", hash); ok {
		t.Error("a wrong password verified")
	}
	other, _ := hashPassword(goodPassword)
	if other == hash {
		t.Error("two hashes of one password are equal: the salt is not random")
	}
}
