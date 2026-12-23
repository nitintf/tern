//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/store"
)

func TestSessions(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	live := auth.Session{ID: rand.Text(), UserID: u.ID, UserAgent: "Firefox", IP: "192.0.2.1", ExpiresAt: time.Now().Add(time.Hour)}
	expired := auth.Session{ID: rand.Text(), UserID: u.ID, ExpiresAt: time.Now().Add(-time.Second)}
	for _, sess := range []auth.Session{live, expired} {
		if err := s.CreateSession(ctx, sess); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.GetSessionUser(ctx, live.ID, u.ID)
	if err != nil || got.ID != u.ID {
		t.Fatalf("GetSessionUser = %+v, %v", got, err)
	}
	if _, err := s.GetSessionUser(ctx, expired.ID, u.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("expired session: error = %v, want ErrNotFound", err)
	}
	if _, err := s.GetSessionUser(ctx, live.ID, u.ID+1); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("another user's session: error = %v, want ErrNotFound", err)
	}

	list, err := s.ListSessions(ctx, u.ID, time.Now().Add(-time.Hour))
	if err != nil || len(list) != 1 || list[0].ID != live.ID || list[0].IP != "192.0.2.1" {
		t.Fatalf("ListSessions = %+v, %v", list, err)
	}
	// Idle since before the cutoff: timed out, so not listed.
	if list, _ := s.ListSessions(ctx, u.ID, time.Now().Add(time.Minute)); len(list) != 0 {
		t.Errorf("idle sessions listed: %+v", list)
	}

	if n, err := s.DeleteExpiredSessions(ctx, time.Now()); err != nil || n < 1 {
		t.Errorf("DeleteExpiredSessions = %d, %v", n, err)
	}
	if err := s.DeleteSession(ctx, u.ID+1, live.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("delete as another user: error = %v, want ErrNotFound", err)
	}
	if err := s.DeleteSession(ctx, u.ID, live.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSessionUser(ctx, live.ID, u.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleted session: error = %v, want ErrNotFound", err)
	}
}

func TestIdentities(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	withPassword := newUser(t, s)
	ghID := rand.Text()

	if err := s.CreateIdentity(ctx, withPassword.ID, "github", ghID); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateIdentity(ctx, withPassword.ID, "github", rand.Text()); !errors.Is(err, store.ErrProviderLinked) {
		t.Errorf("second GitHub login: error = %v, want ErrProviderLinked", err)
	}
	other := newUser(t, s)
	if err := s.CreateIdentity(ctx, other.ID, "github", ghID); !errors.Is(err, store.ErrIdentityTaken) {
		t.Errorf("someone else's login: error = %v, want ErrIdentityTaken", err)
	}
	ids, err := s.ListIdentities(ctx, withPassword.ID)
	if err != nil || len(ids) != 1 || ids[0].Provider != "github" {
		t.Fatalf("ListIdentities = %+v, %v", ids, err)
	}
	if ok, err := s.DeleteIdentity(ctx, withPassword.ID, "github"); err != nil || !ok {
		t.Errorf("delete with a password left = %v, %v", ok, err)
	}

	if ok, err := s.DeleteIdentity(ctx, withPassword.ID, "github"); err != nil || ok {
		t.Errorf("delete again = %v, %v; want false", ok, err)
	}
}

func TestLoginTokens(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	addr := uniqueEmail()
	hash := func() []byte { return []byte(rand.Text()) }
	soon := time.Now().Add(time.Minute)

	first := auth.LoginToken{Email: addr, TokenHash: hash(), CodeHash: hash(), ExpiresAt: soon}
	if _, err := s.CreateLoginToken(ctx, first); err != nil {
		t.Fatal(err)
	}
	second := auth.LoginToken{Email: addr, TokenHash: hash(), CodeHash: hash(), ExpiresAt: soon}
	secondID, err := s.CreateLoginToken(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.CountLoginTokensSince(ctx, addr, time.Now().Add(-time.Hour)); err != nil || n != 2 {
		t.Errorf("CountLoginTokensSince = %d, %v; want 2", n, err)
	}
	// The newer email ended the older one.
	if _, err := s.ConsumeLoginTokenByHash(ctx, first.TokenHash); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("superseded token: error = %v, want ErrNotFound", err)
	}

	active, err := s.GetActiveLoginToken(ctx, addr)
	if err != nil || active.ID != secondID || string(active.CodeHash) != string(second.CodeHash) {
		t.Fatalf("GetActiveLoginToken = %+v, %v", active, err)
	}
	if n, err := s.AddLoginTokenAttempt(ctx, secondID); err != nil || n != 1 {
		t.Errorf("AddLoginTokenAttempt = %d, %v", n, err)
	}
	if got, err := s.ConsumeLoginTokenByID(ctx, secondID); err != nil || got != addr {
		t.Fatalf("ConsumeLoginTokenByID = %q, %v", got, err)
	}
	// Used: works once.
	if _, err := s.ConsumeLoginTokenByHash(ctx, second.TokenHash); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("used token: error = %v, want ErrNotFound", err)
	}
	if _, err := s.GetActiveLoginToken(ctx, addr); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("no active token: error = %v, want ErrNotFound", err)
	}
	if n, err := s.DeleteExpiredLoginTokens(ctx, time.Now().Add(time.Hour)); err != nil || n < 2 {
		t.Errorf("DeleteExpiredLoginTokens = %d, %v", n, err)
	}
}
