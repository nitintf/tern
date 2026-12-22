package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nitintf/tern/internal/events"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/store"
	"github.com/nitintf/tern/internal/store/postgres/db"
)

// Postgres error codes this package handles.
// https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	codeUniqueViolation  = "23505"
	codeSequenceExceeded = "2200H"
)

// NextCodeBlock reserves a block of 1,000 numbers on the primary and
// returns its first number. The caller hands out start .. start+999.
func (s *Store) NextCodeBlock(ctx context.Context) (uint64, error) {
	start, err := db.New(s.primary).NextCodeBlock(ctx)
	if err != nil {
		if pgErrCode(err) == codeSequenceExceeded {
			return 0, store.ErrCodeSpaceExhausted
		}
		return 0, fmt.Errorf("postgres: next code block: %w", err)
	}
	return uint64(start), nil // the sequence stays far below 2^63
}

// CreateLink saves l and a link.created event in one transaction, so the
// event is published if and only if the link exists.
func (s *Store) CreateLink(ctx context.Context, l link.Link) (link.Link, error) {
	var created link.Link
	err := pgx.BeginFunc(ctx, s.primary, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.InsertLink(ctx, db.InsertLinkParams{
			ID:        int64(l.ID), // IDs are below 2^40
			Code:      l.Code,
			Custom:    l.Custom,
			URL:       l.URL,
			CreatedAt: l.CreatedAt,
			ExpiresAt: l.ExpiresAt,
		})
		if err != nil {
			return err
		}
		created = toLink(row)
		payload, err := events.LinkCreated(created)
		if err != nil {
			return err
		}
		return insertEvent(ctx, q, events.TypeLinkCreated, created.Code, payload)
	})
	if err != nil {
		if pgErrCode(err) == codeUniqueViolation && pgConstraint(err) == "links_code_key" {
			return link.Link{}, store.ErrCodeTaken
		}
		return link.Link{}, fmt.Errorf("postgres: create link: %w", err)
	}
	return created, nil
}

// GetLinkByCode reads a link from the replica. A link created a moment ago
// may not be there yet; the redirect service treats that like any miss.
func (s *Store) GetLinkByCode(ctx context.Context, code string) (link.Link, error) {
	row, err := db.New(s.replica).GetLinkByCode(ctx, code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return link.Link{}, store.ErrNotFound
		}
		return link.Link{}, fmt.Errorf("postgres: get link: %w", err)
	}
	return toLink(row), nil
}

// DisableLink turns a link off and saves a link.disabled event in one
// transaction. Disabling a link that is already off changes nothing,
// keeps its original DisabledAt and publishes no second event.
func (s *Store) DisableLink(ctx context.Context, code string, now time.Time) (link.Link, error) {
	var out link.Link
	err := pgx.BeginFunc(ctx, s.primary, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.DisableLink(ctx, db.DisableLinkParams{Code: code, DisabledAt: now.UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			// Either the link does not exist, or it was already disabled.
			existing, err := q.GetLinkByCode(ctx, code)
			if errors.Is(err, pgx.ErrNoRows) {
				return store.ErrNotFound
			}
			if err != nil {
				return err
			}
			out = toLink(existing)
			return nil
		}
		if err != nil {
			return err
		}
		out = toLink(row)
		payload, err := events.LinkDisabled(out)
		if err != nil {
			return err
		}
		return insertEvent(ctx, q, events.TypeLinkDisabled, out.Code, payload)
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return link.Link{}, err
		}
		return link.Link{}, fmt.Errorf("postgres: disable link: %w", err)
	}
	return out, nil
}

// insertEvent writes an outbox row. Debezium publishes payload to the
// topic tern.link with code as the message key.
func insertEvent(ctx context.Context, q *db.Queries, eventType, code string, payload []byte) error {
	return q.InsertOutboxEvent(ctx, db.InsertOutboxEventParams{
		AggregateType: events.AggregateLink,
		AggregateID:   code,
		Type:          eventType,
		Payload:       payload,
	})
}

// toLink converts a generated row into the domain type.
func toLink(r db.Link) link.Link {
	return link.Link{
		ID:         uint64(r.ID), // the id_range constraint keeps it positive
		Code:       r.Code,
		Custom:     r.Custom,
		URL:        r.URL,
		CreatedAt:  r.CreatedAt.UTC(),
		ExpiresAt:  utcPtr(r.ExpiresAt),
		DisabledAt: utcPtr(r.DisabledAt),
	}
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// pgErrCode returns the Postgres error code in err, or "" if err did not
// come from Postgres.
func pgErrCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// pgConstraint returns the name of the constraint err violated, or "".
func pgConstraint(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}
