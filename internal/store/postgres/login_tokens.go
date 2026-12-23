package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/store"
	"github.com/nitintf/tern/internal/store/postgres/db"
)

// Login tokens use the primary: a link must work the moment its email
// arrives.

// CreateLoginToken records a sign-in email and ends earlier unused ones
// for the address. It returns the new row's ID.
func (s *Store) CreateLoginToken(ctx context.Context, t auth.LoginToken) (int64, error) {
	id, err := db.New(s.primary).CreateLoginToken(ctx, db.CreateLoginTokenParams{
		Email: t.Email, TokenHash: t.TokenHash, CodeHash: t.CodeHash, ExpiresAt: t.ExpiresAt,
	})
	if err != nil {
		return 0, fmt.Errorf("postgres: create login token: %w", err)
	}
	return id, nil
}

// CountLoginTokensSince counts sign-in emails sent to the address since.
func (s *Store) CountLoginTokensSince(ctx context.Context, email string, since time.Time) (int, error) {
	n, err := db.New(s.primary).CountLoginTokensSince(ctx, db.CountLoginTokensSinceParams{Email: email, Since: since})
	if err != nil {
		return 0, fmt.Errorf("postgres: count login tokens: %w", err)
	}
	return int(n), nil
}

// ConsumeLoginTokenByHash marks the link with this token hash used and
// returns its email, or store.ErrNotFound if it is unknown, used or
// expired.
func (s *Store) ConsumeLoginTokenByHash(ctx context.Context, tokenHash []byte) (string, error) {
	email, err := db.New(s.primary).ConsumeLoginTokenByHash(ctx, tokenHash)
	return consumed(email, err)
}

// GetActiveLoginToken returns the address's newest working sign-in
// email, or store.ErrNotFound.
func (s *Store) GetActiveLoginToken(ctx context.Context, email string) (auth.LoginToken, error) {
	r, err := db.New(s.primary).GetActiveLoginToken(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.LoginToken{}, store.ErrNotFound
	}
	if err != nil {
		return auth.LoginToken{}, fmt.Errorf("postgres: get login token: %w", err)
	}
	return auth.LoginToken{
		ID: r.ID, Email: r.Email, TokenHash: r.TokenHash, CodeHash: r.CodeHash,
		Attempts: int(r.Attempts), ExpiresAt: r.ExpiresAt.UTC(),
	}, nil
}

// ConsumeLoginTokenByID marks a sign-in email used and returns its
// address, or store.ErrNotFound if it is used or expired by now.
func (s *Store) ConsumeLoginTokenByID(ctx context.Context, id int64) (string, error) {
	email, err := db.New(s.primary).ConsumeLoginTokenByID(ctx, id)
	return consumed(email, err)
}

// AddLoginTokenAttempt counts a wrong code and returns the new total.
func (s *Store) AddLoginTokenAttempt(ctx context.Context, id int64) (int, error) {
	n, err := db.New(s.primary).AddLoginTokenAttempt(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("postgres: add login attempt: %w", err)
	}
	return int(n), nil
}

// DeleteExpiredLoginTokens deletes sign-in emails that expired by before
// and returns how many. The worker runs it.
func (s *Store) DeleteExpiredLoginTokens(ctx context.Context, before time.Time) (int64, error) {
	n, err := db.New(s.primary).DeleteExpiredLoginTokens(ctx, before)
	if err != nil {
		return 0, fmt.Errorf("postgres: delete expired login tokens: %w", err)
	}
	return n, nil
}

func consumed(email string, err error) (string, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return "", store.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("postgres: consume login token: %w", err)
	}
	return email, nil
}
