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

import "errors"

var (
	// ErrNotFound means no link has the requested code.
	ErrNotFound = errors.New("store: not found")

	// ErrCodeTaken means another link already uses the code.
	ErrCodeTaken = errors.New("store: code already taken")

	// ErrCodeSpaceExhausted means the sequence has handed out every number
	// internal/shortcode can encode.
	ErrCodeSpaceExhausted = errors.New("store: code space exhausted")
)
