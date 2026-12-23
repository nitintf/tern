package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/markbates/goth"

	"github.com/nitintf/tern/internal/store"
)

// Identity is a login at an OAuth provider linked to an account.
type Identity struct {
	Provider       string // "google", "github"
	ProviderUserID string // the provider's stable user ID; never shown
	CreatedAt      time.Time
}

// Connection is one provider as the settings page shows it: turned on in
// this deployment, linked to the account, or both.
type Connection struct {
	Provider    string
	Enabled     bool       // users can sign in with it here
	ConnectedAt *time.Time // nil if not linked
}

var (
	// ErrIdentityTaken means the provider login being connected already
	// belongs to another Tern account.
	ErrIdentityTaken = errors.New("auth: that login is linked to another account")
	// ErrAlreadyConnected means the account already has a different login
	// at the provider linked.
	ErrAlreadyConnected = errors.New("auth: a login at this provider is already connected")
	// ErrNotConnected means the account has no login at the provider.
	ErrNotConnected = errors.New("auth: provider not connected")
)

// Connections lists every provider that is turned on or linked to u,
// turned-on providers first, in their configured order.
func (s *Service) Connections(ctx context.Context, u User) ([]Connection, error) {
	ids, err := s.store.ListIdentities(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	linked := make(map[string]time.Time, len(ids))
	for _, id := range ids {
		linked[id.Provider] = id.CreatedAt
	}
	out := make([]Connection, 0, len(s.order)+len(ids))
	for _, name := range s.order {
		c := Connection{Provider: name, Enabled: true}
		if at, ok := linked[name]; ok {
			c.ConnectedAt = &at
			delete(linked, name)
		}
		out = append(out, c)
	}
	// Linked, but the provider has since been turned off here.
	for _, id := range ids {
		if at, ok := linked[id.Provider]; ok {
			out = append(out, Connection{Provider: id.Provider, ConnectedAt: &at})
		}
	}
	return out, nil
}

// connectIdentity links the provider login gu to u. Connecting a login
// that is already u's is a no-op.
func (s *Service) connectIdentity(ctx context.Context, u User, provider string, gu goth.User) error {
	if gu.UserID == "" {
		return fmt.Errorf("auth: %s returned no user ID", provider)
	}
	owner, err := s.store.GetUserByIdentity(ctx, provider, gu.UserID)
	switch {
	case err == nil && owner.ID == u.ID:
		return nil
	case err == nil:
		return ErrIdentityTaken
	case !errors.Is(err, store.ErrNotFound):
		return err
	}
	// The provider's email need not match: the user proved they own both
	// accounts by being signed in here and at the provider.
	err = s.store.CreateIdentity(ctx, u.ID, provider, gu.UserID)
	switch {
	case errors.Is(err, store.ErrIdentityTaken): // lost a race with another account
		return ErrIdentityTaken
	case errors.Is(err, store.ErrProviderLinked):
		return ErrAlreadyConnected
	}
	return err
}

// Disconnect unlinks u's login at provider. Signing in by email always
// remains, so any provider can go.
func (s *Service) Disconnect(ctx context.Context, u User, provider string) error {
	ok, err := s.store.DeleteIdentity(ctx, u.ID, provider)
	if err == nil && !ok {
		return ErrNotConnected
	}
	return err
}
