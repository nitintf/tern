package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/store"
	"github.com/nitintf/tern/internal/store/postgres/db"
)

// Sessions use the primary, like users: a session must work on the very
// next request, and every read here also writes last_seen_at.

// CreateSession records a new signed-in session.
func (s *Store) CreateSession(ctx context.Context, sess auth.Session) error {
	err := db.New(s.primary).CreateSession(ctx, db.CreateSessionParams{
		ID: sess.ID, UserID: sess.UserID, UserAgent: sess.UserAgent, IP: sess.IP, ExpiresAt: sess.ExpiresAt,
	})
	if err != nil {
		return fmt.Errorf("postgres: create session: %w", err)
	}
	return nil
}

// GetSessionUser returns the user of a live session and marks it seen,
// or store.ErrNotFound if the session was signed out or has expired.
func (s *Store) GetSessionUser(ctx context.Context, sessionID string, userID int64) (auth.User, error) {
	row, err := db.New(s.primary).GetSessionUser(ctx, db.GetSessionUserParams{ID: sessionID, UserID: userID})
	return userReadResult("get session user", row, err)
}

// ListSessions returns the user's live sessions, most recently used
// first, leaving out those idle since before idleCutoff.
func (s *Store) ListSessions(ctx context.Context, userID int64, idleCutoff time.Time) ([]auth.Session, error) {
	rows, err := db.New(s.primary).ListSessions(ctx, db.ListSessionsParams{UserID: userID, IdleCutoff: idleCutoff})
	if err != nil {
		return nil, fmt.Errorf("postgres: list sessions: %w", err)
	}
	out := make([]auth.Session, len(rows))
	for i, r := range rows {
		out[i] = auth.Session{
			ID: r.ID, UserID: r.UserID, UserAgent: r.UserAgent, IP: r.IP,
			CreatedAt: r.CreatedAt.UTC(), LastSeenAt: r.LastSeenAt.UTC(), ExpiresAt: r.ExpiresAt.UTC(),
		}
	}
	return out, nil
}

// DeleteSession signs one of the user's sessions out. A session that is
// not the user's, or is already gone, returns store.ErrNotFound.
func (s *Store) DeleteSession(ctx context.Context, userID int64, sessionID string) error {
	n, err := db.New(s.primary).DeleteSession(ctx, db.DeleteSessionParams{ID: sessionID, UserID: userID})
	if err != nil {
		return fmt.Errorf("postgres: delete session: %w", err)
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// DeleteUserSessions signs every session of the user out.
func (s *Store) DeleteUserSessions(ctx context.Context, userID int64) error {
	if err := db.New(s.primary).DeleteUserSessions(ctx, userID); err != nil {
		return fmt.Errorf("postgres: delete user sessions: %w", err)
	}
	return nil
}

// DeleteExpiredSessions deletes sessions whose lifetime ended by now and
// returns how many. The worker runs it.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	n, err := db.New(s.primary).DeleteExpiredSessions(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("postgres: delete expired sessions: %w", err)
	}
	return n, nil
}

// ListIdentities returns the provider logins linked to the user.
func (s *Store) ListIdentities(ctx context.Context, userID int64) ([]auth.Identity, error) {
	rows, err := db.New(s.primary).ListIdentities(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list identities: %w", err)
	}
	out := make([]auth.Identity, len(rows))
	for i, r := range rows {
		out[i] = auth.Identity{Provider: r.Provider, ProviderUserID: r.ProviderUserID, CreatedAt: r.CreatedAt.UTC()}
	}
	return out, nil
}

// CreateIdentity links a provider login to the user. It returns
// store.ErrIdentityTaken if that login belongs to another account, and
// store.ErrProviderLinked if the user already has one at the provider.
func (s *Store) CreateIdentity(ctx context.Context, userID int64, provider, providerUserID string) error {
	err := db.New(s.primary).CreateIdentity(ctx, db.CreateIdentityParams{
		Provider: provider, ProviderUserID: providerUserID, UserID: userID,
	})
	if pgErrCode(err) == codeUniqueViolation {
		switch pgConstraint(err) {
		case "user_identities_pkey":
			return store.ErrIdentityTaken
		case "user_identities_user_provider_key":
			return store.ErrProviderLinked
		}
	}
	if err != nil {
		return fmt.Errorf("postgres: create identity: %w", err)
	}
	return nil
}

// DeleteIdentity unlinks the user's login at provider. It reports false
// if there was none.
func (s *Store) DeleteIdentity(ctx context.Context, userID int64, provider string) (bool, error) {
	n, err := db.New(s.primary).DeleteIdentity(ctx, db.DeleteIdentityParams{UserID: userID, Provider: provider})
	if err != nil {
		return false, fmt.Errorf("postgres: delete identity: %w", err)
	}
	return n > 0, nil
}
