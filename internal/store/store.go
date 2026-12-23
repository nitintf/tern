// Package store holds what every storage implementation shares: the errors
// callers check for. The Postgres implementation is in store/postgres.
//
// Callers never see database errors. A missing row is ErrNotFound and a
// duplicate code is ErrCodeTaken, whatever the database underneath.
//
// There is no Store interface here on purpose. Each consumer declares the
// small interface it needs (the API needs CreateLink, the redirect service
// only GetLinkByCode), so tests can pass a tiny fake.
package store

import (
	"errors"
	"time"
)

var (
	// ErrNotFound means no link has the requested code.
	ErrNotFound = errors.New("store: not found")

	// ErrCodeTaken means another link already uses the code.
	ErrCodeTaken = errors.New("store: code already taken")

	// ErrEmailTaken means another account already uses the email.
	ErrEmailTaken = errors.New("store: email already taken")

	// ErrCodeSpaceExhausted means the sequence has handed out every number
	// internal/shortcode can encode.
	ErrCodeSpaceExhausted = errors.New("store: code space exhausted")
)

// SlotStatus describes a replication slot, which Debezium reads the outbox
// through.
type SlotStatus struct {
	// Active is true while Debezium is connected and streaming.
	Active bool
	// LagBytes is how much committed WAL Debezium has not confirmed yet.
	LagBytes int64
}

// IdempotencyRecord is a stored idempotency key and, once the first
// request finished, the response it got.
type IdempotencyRecord struct {
	Key         string
	RequestHash []byte
	// Done is false while the first request is still running.
	Done        bool
	StatusCode  int
	ContentType string
	Location    string
	Body        []byte
	CreatedAt   time.Time
}

// LinkCursor marks where a page of links ended: the next page holds the
// links created before it. CreatedAt and ID together are unique, so no
// link is skipped or shown twice, even when two share a timestamp.
type LinkCursor struct {
	CreatedAt time.Time
	ID        uint64
}
