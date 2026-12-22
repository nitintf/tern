package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nitintf/tern/internal/store"
	"github.com/nitintf/tern/internal/store/postgres/db"
)

// Idempotency keys always use the primary: a retry must see the key the
// first request wrote a moment ago, which a replica cannot promise.

// ClaimIdempotencyKey records that a request with key has started. It
// returns false if the key exists already.
func (s *Store) ClaimIdempotencyKey(ctx context.Context, key string, requestHash []byte, now time.Time) (bool, error) {
	n, err := db.New(s.primary).ClaimIdempotencyKey(ctx, db.ClaimIdempotencyKeyParams{
		Key: key, RequestHash: requestHash, CreatedAt: now,
	})
	if err != nil {
		return false, fmt.Errorf("postgres: claim idempotency key: %w", err)
	}
	return n == 1, nil
}

// GetIdempotencyKey returns the stored key, or store.ErrNotFound.
func (s *Store) GetIdempotencyKey(ctx context.Context, key string) (store.IdempotencyRecord, error) {
	row, err := db.New(s.primary).GetIdempotencyKey(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return store.IdempotencyRecord{}, store.ErrNotFound
		}
		return store.IdempotencyRecord{}, fmt.Errorf("postgres: get idempotency key: %w", err)
	}
	rec := store.IdempotencyRecord{
		Key:         row.Key,
		RequestHash: row.RequestHash,
		Body:        row.ResponseBody,
		CreatedAt:   row.CreatedAt,
	}
	if row.StatusCode != nil {
		rec.Done, rec.StatusCode = true, int(*row.StatusCode)
	}
	if row.ContentType != nil {
		rec.ContentType = *row.ContentType
	}
	if row.Location != nil {
		rec.Location = *row.Location
	}
	return rec, nil
}

// SaveIdempotencyResponse stores the response of the request that
// claimed key, for retries to replay.
func (s *Store) SaveIdempotencyResponse(ctx context.Context, rec store.IdempotencyRecord) error {
	status := int32(rec.StatusCode) //nolint:gosec // HTTP status codes are three digits
	err := db.New(s.primary).SaveIdempotencyResponse(ctx, db.SaveIdempotencyResponseParams{
		Key:          rec.Key,
		StatusCode:   &status,
		ContentType:  &rec.ContentType,
		Location:     &rec.Location,
		ResponseBody: rec.Body,
	})
	if err != nil {
		return fmt.Errorf("postgres: save idempotency response: %w", err)
	}
	return nil
}

// DeleteIdempotencyKey deletes key, but only if it was created at
// createdAt: the row the caller saw, not a newer one.
func (s *Store) DeleteIdempotencyKey(ctx context.Context, key string, createdAt time.Time) error {
	err := db.New(s.primary).DeleteIdempotencyKey(ctx, db.DeleteIdempotencyKeyParams{Key: key, CreatedAt: createdAt})
	if err != nil {
		return fmt.Errorf("postgres: delete idempotency key: %w", err)
	}
	return nil
}

// DeleteIdempotencyKeysBefore deletes up to batchSize keys created before
// cutoff, oldest first, and returns how many it deleted.
func (s *Store) DeleteIdempotencyKeysBefore(ctx context.Context, cutoff time.Time, batchSize int32) (int64, error) {
	n, err := db.New(s.primary).DeleteIdempotencyKeysBefore(ctx, db.DeleteIdempotencyKeysBeforeParams{
		Before: cutoff, BatchSize: batchSize,
	})
	if err != nil {
		return 0, fmt.Errorf("postgres: delete idempotency keys: %w", err)
	}
	return n, nil
}
