package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/store"
	"github.com/nitintf/tern/internal/store/postgres/db"
)

// Users always use the primary: a user who just signed up must be able
// to log in at once.

// CreateUser creates an account with a password. A used email returns
// store.ErrEmailTaken.
func (s *Store) CreateUser(ctx context.Context, email, passwordHash string) (auth.User, error) {
	row, err := db.New(s.primary).CreateUser(ctx, db.CreateUserParams{Email: email, PasswordHash: &passwordHash})
	if err != nil {
		return auth.User{}, userWriteErr("create user", err)
	}
	return toUser(row), nil
}

// CreateUserWithIdentity creates an account without a password and links
// it to a login at an OAuth provider, in one statement.
func (s *Store) CreateUserWithIdentity(ctx context.Context, email, provider, providerUserID string) (auth.User, error) {
	row, err := db.New(s.primary).CreateUserWithIdentity(ctx, db.CreateUserWithIdentityParams{
		Email: email, Provider: provider, ProviderUserID: providerUserID,
	})
	if err != nil {
		return auth.User{}, userWriteErr("create user with identity", err)
	}
	return toUser(db.User(row)), nil
}

// GetUserByID returns the user, or store.ErrNotFound.
func (s *Store) GetUserByID(ctx context.Context, id int64) (auth.User, error) {
	row, err := db.New(s.primary).GetUserByID(ctx, id)
	return userReadResult("get user", row, err)
}

// GetUserByEmail returns the user with the lowercased email, or
// store.ErrNotFound.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (auth.User, error) {
	row, err := db.New(s.primary).GetUserByEmail(ctx, email)
	return userReadResult("get user by email", row, err)
}

// GetUserByIdentity returns the user linked to a provider login, or
// store.ErrNotFound.
func (s *Store) GetUserByIdentity(ctx context.Context, provider, providerUserID string) (auth.User, error) {
	row, err := db.New(s.primary).GetUserByIdentity(ctx, db.GetUserByIdentityParams{
		Provider: provider, ProviderUserID: providerUserID,
	})
	return userReadResult("get user by identity", db.User(row), err)
}

// BumpSessionVersion invalidates all the user's sessions and returns the
// new version.
func (s *Store) BumpSessionVersion(ctx context.Context, userID int64) (int32, error) {
	v, err := db.New(s.primary).BumpSessionVersion(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, store.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("postgres: bump session version: %w", err)
	}
	return v, nil
}

func userReadResult(op string, row db.User, err error) (auth.User, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, store.ErrNotFound
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("postgres: %s: %w", op, err)
	}
	return toUser(row), nil
}

func userWriteErr(op string, err error) error {
	if pgErrCode(err) == codeUniqueViolation && pgConstraint(err) == "users_email_key" {
		return store.ErrEmailTaken
	}
	return fmt.Errorf("postgres: %s: %w", op, err)
}

func toUser(r db.User) auth.User {
	u := auth.User{
		ID:             r.ID,
		Email:          r.Email,
		SessionVersion: r.SessionVersion,
		CreatedAt:      r.CreatedAt.UTC(),
	}
	if r.PasswordHash != nil {
		u.PasswordHash = *r.PasswordHash
	}
	return u
}
