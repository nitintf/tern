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

	"github.com/nitintf/tern/internal/email"
	"github.com/nitintf/tern/internal/store"
)

// memStore is an in-memory Store.
type memStore struct {
	mu         sync.Mutex
	users      map[int64]User
	identities map[string]int64 // "provider/id" -> user ID
	sessions   map[string]Session
	tokens     []LoginToken
	used       map[int64]bool
}

func newMemStore() *memStore {
	return &memStore{users: map[int64]User{}, identities: map[string]int64{}, sessions: map[string]Session{}, used: map[int64]bool{}}
}

func (m *memStore) create(email string) (User, error) {
	for _, u := range m.users {
		if u.Email == email {
			return User{}, store.ErrEmailTaken
		}
	}
	u := User{ID: int64(len(m.users) + 1), Email: email, SessionVersion: 1, CreatedAt: time.Now()}
	m.users[u.ID] = u
	return u, nil
}

func (m *memStore) CreateUser(_ context.Context, email string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.create(email)
}

func (m *memStore) CreateUserWithIdentity(_ context.Context, email, provider, id string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, err := m.create(email)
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

func (m *memStore) CreateSession(_ context.Context, sess Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess.CreatedAt, sess.LastSeenAt = time.Now(), time.Now()
	m.sessions[sess.ID] = sess
	return nil
}

func (m *memStore) GetSessionUser(ctx context.Context, id string, userID int64) (User, error) {
	m.mu.Lock()
	sess, ok := m.sessions[id]
	m.mu.Unlock()
	if !ok || sess.UserID != userID {
		return User{}, store.ErrNotFound
	}
	return m.GetUserByID(ctx, userID)
}

func (m *memStore) ListSessions(_ context.Context, userID int64, _ time.Time) ([]Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Session
	for _, s := range m.sessions {
		if s.UserID == userID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *memStore) DeleteSession(_ context.Context, userID int64, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[id]; !ok || s.UserID != userID {
		return store.ErrNotFound
	}
	delete(m.sessions, id)
	return nil
}

func (m *memStore) DeleteUserSessions(_ context.Context, userID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.sessions {
		if s.UserID == userID {
			delete(m.sessions, id)
		}
	}
	return nil
}

func (m *memStore) ListIdentities(_ context.Context, userID int64) ([]Identity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Identity
	for key, uid := range m.identities {
		if uid == userID {
			provider, id, _ := strings.Cut(key, "/")
			out = append(out, Identity{Provider: provider, ProviderUserID: id, CreatedAt: time.Now()})
		}
	}
	return out, nil
}

func (m *memStore) CreateIdentity(_ context.Context, userID int64, provider, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.identities[provider+"/"+id]; ok {
		return store.ErrIdentityTaken
	}
	for key, uid := range m.identities {
		if uid == userID && strings.HasPrefix(key, provider+"/") {
			return store.ErrProviderLinked
		}
	}
	m.identities[provider+"/"+id] = userID
	return nil
}

func (m *memStore) DeleteIdentity(_ context.Context, userID int64, provider string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var mine, others []string
	for key, uid := range m.identities {
		if uid != userID {
			continue
		}
		if strings.HasPrefix(key, provider+"/") {
			mine = append(mine, key)
		} else {
			others = append(others, key)
		}
	}
	_ = others
	if len(mine) == 0 {
		return false, nil
	}
	delete(m.identities, mine[0])
	return true, nil
}

func (m *memStore) live(t LoginToken) bool {
	return !m.used[t.ID] && time.Now().Before(t.ExpiresAt)
}

func (m *memStore) CreateLoginToken(_ context.Context, t LoginToken) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.tokens {
		if m.tokens[i].Email == t.Email && m.live(m.tokens[i]) {
			m.tokens[i].ExpiresAt = time.Now() // superseded
		}
	}
	t.ID = int64(len(m.tokens) + 1)
	m.tokens = append(m.tokens, t)
	return t.ID, nil
}

func (m *memStore) CountLoginTokensSince(_ context.Context, email string, _ time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, t := range m.tokens {
		if t.Email == email {
			n++
		}
	}
	return n, nil
}

func (m *memStore) consume(match func(LoginToken) bool) (string, error) {
	for _, t := range m.tokens {
		if match(t) && m.live(t) {
			m.used[t.ID] = true
			return t.Email, nil
		}
	}
	return "", store.ErrNotFound
}

func (m *memStore) ConsumeLoginTokenByHash(_ context.Context, hash []byte) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.consume(func(t LoginToken) bool { return string(t.TokenHash) == string(hash) })
}

func (m *memStore) ConsumeLoginTokenByID(_ context.Context, id int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.consume(func(t LoginToken) bool { return t.ID == id })
}

func (m *memStore) GetActiveLoginToken(_ context.Context, email string) (LoginToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.tokens) - 1; i >= 0; i-- {
		if t := m.tokens[i]; t.Email == email && m.live(t) {
			return t, nil
		}
	}
	return LoginToken{}, store.ErrNotFound
}

func (m *memStore) AddLoginTokenAttempt(_ context.Context, id int64) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[id-1].Attempts++
	return m.tokens[id-1].Attempts, nil
}

// fakeMailer keeps the emails it is asked to send.
type fakeMailer struct {
	mu   sync.Mutex
	sent []email.Message
}

func (f *fakeMailer) Send(_ context.Context, m email.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

func (f *fakeMailer) last(t *testing.T) email.Message {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sent) == 0 {
		t.Fatal("no email was sent")
	}
	return f.sent[len(f.sent)-1]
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
	mail     *fakeMailer
	provider *fakeProvider
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	st := newMemStore()
	mail := &fakeMailer{}
	p := &fakeProvider{user: goth.User{UserID: "gh-42", Email: "Octo@Example.com"}}
	svc, err := New(Config{
		Store:      st,
		Sessions:   NewSessions(memstore.New(), SessionConfig{Lifetime: time.Hour, IdleTimeout: time.Hour}),
		Log:        slog.New(slog.DiscardHandler),
		Mailer:     mail,
		VerifyURL:  "https://app.example/verify",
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
	return &testEnv{srv: srv, store: st, mail: mail, provider: p}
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

func jsonBody(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// startLogin asks for a sign-in email to addr and returns its link's
// token and code.
func (e *testEnv) startLogin(t *testing.T, c *http.Client, addr string) (token, code string) {
	t.Helper()
	if resp := e.send(t, c, http.MethodPost, "/auth/email/start", jsonBody(startRequest{Email: addr})); resp.status != http.StatusAccepted {
		t.Fatalf("start = %d %s", resp.status, resp.body)
	}
	m := e.mail.last(t)
	u, err := url.Parse(m.Data.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("token"), m.Data.Code
}

// signIn signs c in as addr through the emailed link. headers are sent
// with both requests, such as a User-Agent.
func (e *testEnv) signIn(t *testing.T, c *http.Client, addr string, headers ...string) userResponse {
	t.Helper()
	resp := e.send(t, c, http.MethodPost, "/auth/email/start", jsonBody(startRequest{Email: addr}), headers...)
	if resp.status != http.StatusAccepted {
		t.Fatalf("start = %d %s", resp.status, resp.body)
	}
	u, _ := url.Parse(e.mail.last(t).Data.URL)
	resp = e.send(t, c, http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Token: u.Query().Get("token")}), headers...)
	if resp.status != http.StatusOK && resp.status != http.StatusCreated {
		t.Fatalf("verify = %d %s", resp.status, resp.body)
	}
	var got userResponse
	_ = json.Unmarshal(resp.body, &got)
	return got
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

func TestEmailSignInCreatesAccount(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	token, _ := e.startLogin(t, c, " Ann@Example.COM ")
	m := e.mail.last(t)
	if m.To != "ann@example.com" || m.Template != email.SignUp || !strings.HasPrefix(m.Data.URL, "https://app.example/verify?token=") {
		t.Errorf("email = %+v", m)
	}
	if len(e.store.users) != 0 {
		t.Error("an account was created before the email was confirmed")
	}

	resp := e.send(t, c, http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Token: token}))
	var got userResponse
	_ = json.Unmarshal(resp.body, &got)
	if resp.status != http.StatusCreated || got.Email != "ann@example.com" {
		t.Fatalf("verify = %d %s", resp.status, resp.body)
	}
	if resp := e.send(t, c, http.MethodGet, "/auth/me", ""); resp.status != http.StatusOK {
		t.Errorf("/auth/me after sign-in = %d", resp.status)
	}

	// The link works once.
	if resp := e.send(t, e.client(t), http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Token: token})); resp.status != http.StatusBadRequest ||
		!strings.Contains(string(resp.body), "invalid_link") {
		t.Errorf("reused link = %d %s, want 400 invalid_link", resp.status, resp.body)
	}

	// Next time it is a sign-in to the same account.
	again := e.signIn(t, e.client(t), "ann@example.com")
	if e.mail.last(t).Template != email.SignIn || again.ID != got.ID || len(e.store.users) != 1 {
		t.Errorf("second sign-in: template %s, user %+v, %d users", e.mail.last(t).Template, again, len(e.store.users))
	}
}

func TestEmailSignInWithCode(t *testing.T) {
	e := newTestEnv(t)
	_, code := e.startLogin(t, e.client(t), "ann@example.com")
	c := e.client(t) // another device

	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	resp := e.send(t, c, http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Email: "ann@example.com", Code: wrong}))
	if resp.status != http.StatusBadRequest || !strings.Contains(string(resp.body), "invalid_code") {
		t.Fatalf("wrong code = %d %s", resp.status, resp.body)
	}
	if resp := e.send(t, c, http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Email: "ANN@example.com", Code: code})); resp.status != http.StatusCreated {
		t.Fatalf("right code = %d %s", resp.status, resp.body)
	}
	if resp := e.send(t, c, http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Email: "ann@example.com", Code: code})); resp.status != http.StatusBadRequest {
		t.Errorf("reused code = %d, want 400", resp.status)
	}
}

func TestEmailCodeStopsAfterWrongGuesses(t *testing.T) {
	e := newTestEnv(t)
	_, code := e.startLogin(t, e.client(t), "ann@example.com")
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	c := e.client(t)
	for range maxCodeAttempts {
		e.send(t, c, http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Email: "ann@example.com", Code: wrong}))
	}
	if resp := e.send(t, c, http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Email: "ann@example.com", Code: code})); resp.status != http.StatusBadRequest {
		t.Errorf("right code after %d wrong ones = %d, want 400", maxCodeAttempts, resp.status)
	}
}

func TestNewEmailReplacesOld(t *testing.T) {
	e := newTestEnv(t)
	old, _ := e.startLogin(t, e.client(t), "ann@example.com")
	e.startLogin(t, e.client(t), "ann@example.com")
	if resp := e.send(t, e.client(t), http.MethodPost, "/auth/email/verify", jsonBody(verifyRequest{Token: old})); resp.status != http.StatusBadRequest {
		t.Errorf("superseded link = %d, want 400", resp.status)
	}
}

func TestEmailStartRefusals(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	if resp := e.send(t, c, http.MethodPost, "/auth/email/start", jsonBody(startRequest{Email: "not-an-email"})); resp.status != http.StatusBadRequest {
		t.Errorf("bad email = %d, want 400", resp.status)
	}
	if resp := e.send(t, c, http.MethodPost, "/auth/email/start", `{"email":"a@example.com","admin":true}`); resp.status != http.StatusBadRequest {
		t.Errorf("unknown field = %d, want 400", resp.status)
	}
	for range maxEmailsPerHour {
		e.startLogin(t, c, "ann@example.com")
	}
	resp := e.send(t, c, http.MethodPost, "/auth/email/start", jsonBody(startRequest{Email: "ann@example.com"}))
	if resp.status != http.StatusTooManyRequests {
		t.Errorf("email %d in an hour = %d, want 429", maxEmailsPerHour+1, resp.status)
	}
}

func TestSignInLinkKeepsOnlySafeRedirects(t *testing.T) {
	e := newTestEnv(t)
	for _, tc := range []struct{ redirect, want string }{
		{"/links?status=active", "/links?status=active"},
		{"//evil.example", ""},
		{"https://evil.example", ""},
		{`/\evil.example`, ""},
	} {
		e.send(t, e.client(t), http.MethodPost, "/auth/email/start", jsonBody(startRequest{Email: "a@example.com", Redirect: tc.redirect}))
		u, _ := url.Parse(e.mail.last(t).Data.URL)
		if got := u.Query().Get("redirect"); got != tc.want {
			t.Errorf("redirect %q: link has %q, want %q", tc.redirect, got, tc.want)
		}
		e.store.tokens = nil // keep under the per-address limit
	}
}

func TestSignInReplacesSessionToken(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	// Get a session before signing in, like a visitor who browsed first.
	e.send(t, c, http.MethodGet, "/auth/fake/login", "")
	before := sessionCookie(t, c, e.srv.URL)
	e.signIn(t, c, "ann@example.com")
	if after := sessionCookie(t, c, e.srv.URL); before == "" || after == before {
		t.Errorf("session token was not replaced at sign-in (before %q, after %q)", before, after)
	}
}

func TestLogout(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	e.signIn(t, c, "ann@example.com")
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
	e.signIn(t, laptop, "ann@example.com")
	e.signIn(t, phone, "ann@example.com")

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
	resp := e.send(t, c, http.MethodPost, "/auth/email/start", jsonBody(startRequest{Email: "ann@example.com"}),
		"Sec-Fetch-Site", "cross-site")
	if resp.status != http.StatusForbidden {
		t.Errorf("cross-site POST = %d, want 403", resp.status)
	}
	if len(e.mail.sent) != 0 {
		t.Error("a cross-site request sent a sign-in email")
	}
}

// oauthLogin runs the provider round trip; tamper may change the
// callback's query, as an attacker would.
func (e *testEnv) oauthLogin(t *testing.T, c *http.Client, tamper func(url.Values)) reply {
	t.Helper()
	return e.oauthRoundTrip(t, c, "/auth/fake/login", tamper)
}

// oauthRoundTrip starts an OAuth flow at start (login or connect) and
// follows it to the callback.
func (e *testEnv) oauthRoundTrip(t *testing.T, c *http.Client, start string, tamper func(url.Values)) reply {
	t.Helper()
	resp := e.send(t, c, http.MethodGet, start, "")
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
	if len(e.store.users) != 1 || e.store.users[1].Email != "octo@example.com" {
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
	t.Run("email has an account", func(t *testing.T) {
		e := newTestEnv(t)
		e.signIn(t, e.client(t), "octo@example.com")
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

func TestSessionsListAndRevoke(t *testing.T) {
	e := newTestEnv(t)
	laptop, phone := e.client(t), e.client(t)
	e.signIn(t, laptop, "ann@example.com", "User-Agent", "laptop")
	e.signIn(t, phone, "ann@example.com", "User-Agent", "phone")

	var list struct {
		Sessions []sessionResponse `json:"sessions"`
	}
	resp := e.send(t, laptop, http.MethodGet, "/auth/sessions", "")
	if err := json.Unmarshal(resp.body, &list); err != nil || resp.status != http.StatusOK {
		t.Fatalf("GET /auth/sessions = %d %s", resp.status, resp.body)
	}
	if len(list.Sessions) != 2 {
		t.Fatalf("got %d sessions, want 2", len(list.Sessions))
	}
	var phoneID string
	for _, s := range list.Sessions {
		if s.UserAgent == "laptop" != s.Current {
			t.Errorf("session %q: current = %v", s.UserAgent, s.Current)
		}
		if s.UserAgent == "phone" {
			phoneID = s.ID
		}
	}

	if resp := e.send(t, laptop, http.MethodDelete, "/auth/sessions/"+phoneID, ""); resp.status != http.StatusNoContent {
		t.Fatalf("revoke = %d", resp.status)
	}
	if resp := e.send(t, phone, http.MethodGet, "/auth/me", ""); resp.status != http.StatusUnauthorized {
		t.Errorf("revoked device /auth/me = %d, want 401", resp.status)
	}
	if resp := e.send(t, laptop, http.MethodGet, "/auth/me", ""); resp.status != http.StatusOK {
		t.Errorf("this device /auth/me = %d, want 200", resp.status)
	}

	// Another account's session ID is not found, not revoked.
	other := e.client(t)
	e.signIn(t, other, "bob@example.com")
	if resp := e.send(t, other, http.MethodDelete, "/auth/sessions/"+list.Sessions[0].ID, ""); resp.status != http.StatusNotFound {
		t.Errorf("revoking someone else's session = %d, want 404", resp.status)
	}
}

func TestConnectProvider(t *testing.T) {
	e := newTestEnv(t)
	ann := e.client(t)
	e.signIn(t, ann, "ann@example.com")

	resp := e.oauthRoundTrip(t, ann, "/auth/fake/connect", nil)
	if loc := resp.header.Get("Location"); loc != "/settings?connected=fake" {
		t.Fatalf("connect: Location = %q", loc)
	}
	// The provider's email differs from the account's; it is linked anyway,
	// and now logs Ann in.
	if resp := e.oauthLogin(t, e.client(t), nil); resp.header.Get("Location") != "/done" {
		t.Errorf("login through the connected provider: Location = %q", resp.header.Get("Location"))
	}

	// The same provider login cannot be connected to a second account.
	bob := e.client(t)
	e.signIn(t, bob, "bob@example.com")
	if loc := e.oauthRoundTrip(t, bob, "/auth/fake/connect", nil).header.Get("Location"); loc != "/settings?connect_error=identity_taken" {
		t.Errorf("connect a taken login: Location = %q", loc)
	}

	// Ann has a password, so the provider can go.
	if resp := e.send(t, ann, http.MethodDelete, "/auth/connections/fake", ""); resp.status != http.StatusNoContent {
		t.Errorf("disconnect = %d", resp.status)
	}
	if resp := e.send(t, ann, http.MethodDelete, "/auth/connections/fake", ""); resp.status != http.StatusNotFound {
		t.Errorf("disconnect again = %d, want 404", resp.status)
	}
}

func TestConnectNeedsLogin(t *testing.T) {
	e := newTestEnv(t)
	if resp := e.send(t, e.client(t), http.MethodGet, "/auth/fake/connect", ""); resp.status != http.StatusUnauthorized {
		t.Errorf("connect while signed out = %d, want 401", resp.status)
	}
}

func TestDisconnectOAuthOnlyAccount(t *testing.T) {
	e := newTestEnv(t)
	c := e.client(t)
	e.oauthLogin(t, c, nil) // an account made through the provider

	var list struct {
		Connections []connectionResponse `json:"connections"`
	}
	resp := e.send(t, c, http.MethodGet, "/auth/connections", "")
	if err := json.Unmarshal(resp.body, &list); err != nil || len(list.Connections) != 1 ||
		!list.Connections[0].Enabled || list.Connections[0].ConnectedAt == nil {
		t.Errorf("connections = %s", resp.body)
	}
	// Email sign-in always remains, so even the only provider can go.
	if resp := e.send(t, c, http.MethodDelete, "/auth/connections/fake", ""); resp.status != http.StatusNoContent {
		t.Errorf("disconnect = %d %s", resp.status, resp.body)
	}
	if e.signIn(t, e.client(t), "octo@example.com").ID != 1 {
		t.Error("the account cannot sign in by email after disconnecting")
	}
}
