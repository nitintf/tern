//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/store"
)

// newUser creates a user with a unique email.
func newUser(t *testing.T, s *Store) auth.User {
	t.Helper()
	u, err := s.CreateUser(context.Background(), uniqueEmail(), "$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return u
}

func uniqueEmail() string { return strings.ToLower(rand.Text()) + "@example.com" }

func TestCreateAndGetUser(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	email := uniqueEmail()
	created, err := s.CreateUser(ctx, email, "hash")
	if err != nil {
		t.Fatal(err)
	}
	want := auth.User{ID: created.ID, Email: email, PasswordHash: "hash", SessionVersion: 1}
	if diff := cmp.Diff(want, created, cmpopts.IgnoreFields(auth.User{}, "CreatedAt")); diff != "" {
		t.Errorf("created user mismatch (-want +got):\n%s", diff)
	}

	byID, err := s.GetUserByID(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	byEmail, err := s.GetUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(created, byID); diff != "" {
		t.Errorf("GetUserByID mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(created, byEmail); diff != "" {
		t.Errorf("GetUserByEmail mismatch (-want +got):\n%s", diff)
	}
}

func TestCreateUserEmailTaken(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	if _, err := s.CreateUser(ctx, u.Email, "hash"); !errors.Is(err, store.ErrEmailTaken) {
		t.Errorf("CreateUser with a used email: error = %v, want ErrEmailTaken", err)
	}
	if _, err := s.CreateUserWithIdentity(ctx, u.Email, "github", rand.Text()); !errors.Is(err, store.ErrEmailTaken) {
		t.Errorf("CreateUserWithIdentity with a used email: error = %v, want ErrEmailTaken", err)
	}
}

func TestUserWithIdentity(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	providerID := rand.Text()
	created, err := s.CreateUserWithIdentity(ctx, uniqueEmail(), "github", providerID)
	if err != nil {
		t.Fatal(err)
	}
	if created.HasPassword() {
		t.Error("an OAuth-only user has a password")
	}
	got, err := s.GetUserByIdentity(ctx, "github", providerID)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(created, got); diff != "" {
		t.Errorf("GetUserByIdentity mismatch (-want +got):\n%s", diff)
	}
	// The same ID at another provider is another person.
	if _, err := s.GetUserByIdentity(ctx, "google", providerID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("other provider: error = %v, want ErrNotFound", err)
	}
}

func TestBumpSessionVersion(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	v, err := s.BumpSessionVersion(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v != u.SessionVersion+1 {
		t.Errorf("version = %d, want %d", v, u.SessionVersion+1)
	}
	if _, err := s.BumpSessionVersion(ctx, -1); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown user: error = %v, want ErrNotFound", err)
	}
}

func TestGetUserNotFound(t *testing.T) {
	s, _ := openStore(t)
	if _, err := s.GetUserByEmail(context.Background(), uniqueEmail()); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestListLinks(t *testing.T) {
	s, pool := openStore(t)
	ctx := context.Background()
	owner := newUser(t, s)
	var created []string
	for range 3 {
		l := newLink(t, s, pool)
		l.OwnerID = owner.ID
		if _, err := s.CreateLink(ctx, l); err != nil {
			t.Fatal(err)
		}
		created = append([]string{l.Code}, created...) // newest first
	}

	first, err := s.ListLinks(ctx, owner.ID, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	last := first[len(first)-1]
	rest, err := s.ListLinks(ctx, owner.ID, &store.LinkCursor{CreatedAt: last.CreatedAt, ID: last.ID}, 2)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range append(first, rest...) {
		got = append(got, l.Code)
	}
	if diff := cmp.Diff(created, got); diff != "" {
		t.Errorf("listed codes (-want +got):\n%s", diff)
	}

	if others, _ := s.ListLinks(ctx, newUser(t, s).ID, nil, 10); len(others) != 0 {
		t.Errorf("another user lists %d links, want 0", len(others))
	}
}
