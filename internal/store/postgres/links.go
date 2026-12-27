package postgres

import (
	"context"
	"encoding/json"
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

// CodeBlockSize returns how many IDs each NextCodeBlock call reserves:
// the sequence's INCREMENT BY. The allocator reads it here rather than
// from config, so the two can never disagree.
func (s *Store) CodeBlockSize(ctx context.Context) (uint64, error) {
	size, err := db.New(s.primary).CodeBlockSize(ctx)
	if err != nil {
		return 0, fmt.Errorf("postgres: code block size: %w", err)
	}
	if size <= 0 {
		return 0, fmt.Errorf("postgres: link_code_seq increments by %d, want a positive number", size)
	}
	return uint64(size), nil
}

// CreateLink saves l and its link.created event in one statement, so the
// event exists if and only if the link does. One round trip.
//
// The event is built from l before the insert, so l is first rounded the
// way Postgres stores it (microseconds, UTC). The event then matches the
// saved row exactly.
func (s *Store) CreateLink(ctx context.Context, l link.Link) (link.Link, error) {
	l = normalize(l)
	payload, err := events.LinkCreated(l)
	if err != nil {
		return link.Link{}, fmt.Errorf("postgres: create link: %w", err)
	}
	geo, err := geoToDB(l.Targets.Geo)
	if err != nil {
		return link.Link{}, fmt.Errorf("postgres: create link: %w", err)
	}

	row, err := db.New(s.primary).CreateLink(ctx, db.CreateLinkParams{
		ID:            int64(l.ID), // IDs are below 2^40
		Code:          l.Code,
		Custom:        l.Custom,
		URL:           l.URL,
		CreatedAt:     l.CreatedAt,
		ExpiresAt:     l.ExpiresAt,
		OwnerID:       ownerToDB(l.OwnerID),
		IosURL:        textToDB(l.Targets.IOS),
		AndroidURL:    textToDB(l.Targets.Android),
		Geo:           geo,
		AggregateType: events.AggregateLink,
		EventType:     events.TypeLinkCreated,
		Payload:       payload,
	})
	if err != nil {
		if pgErrCode(err) == codeUniqueViolation && pgConstraint(err) == "links_code_key" {
			return link.Link{}, store.ErrCodeTaken
		}
		return link.Link{}, fmt.Errorf("postgres: create link: %w", err)
	}
	return toLink(db.Link(row)), nil
}

// GetLinkByCode reads a link from the replica. A link created a moment ago
// may not be there yet; the redirect service treats that like any miss.
func (s *Store) GetLinkByCode(ctx context.Context, code string) (link.Link, error) {
	return getLink(ctx, db.New(s.replica), code)
}

// DisableLink turns off the link with code if ownerID owns it, and saves
// its link.disabled event. A link owned by someone else is reported as
// store.ErrNotFound, so callers cannot learn which codes exist. Disabling
// a link that is already off changes nothing, keeps its original
// DisabledAt and publishes no second event.
//
// It takes two round trips: one read, because the event carries the whole
// link and must be built before the write, then one statement that
// updates the link and writes the event together.
func (s *Store) DisableLink(ctx context.Context, code string, ownerID int64, now time.Time) (link.Link, error) {
	return s.disable(ctx, code, now, link.ReasonOwner, func(l link.Link) bool { return l.OwnerID == ownerID })
}

// BlockLink disables the link with code because its destination is
// unsafe, whoever owns it, and saves its link.disabled event. Like
// DisableLink, it changes nothing when the link is already off.
func (s *Store) BlockLink(ctx context.Context, code string, reason link.Reason, now time.Time) (link.Link, error) {
	return s.disable(ctx, code, now, reason, func(link.Link) bool { return true })
}

func (s *Store) disable(ctx context.Context, code string, now time.Time, reason link.Reason, allowed func(link.Link) bool) (link.Link, error) {
	q := db.New(s.primary)
	l, err := getLink(ctx, q, code)
	if err != nil {
		return link.Link{}, err
	}
	if !allowed(l) {
		return link.Link{}, store.ErrNotFound
	}
	if l.DisabledAt != nil {
		return l, nil // already off: nothing to write
	}

	l.Disable(now, reason)
	l = normalize(l)
	payload, err := events.LinkDisabled(l)
	if err != nil {
		return link.Link{}, fmt.Errorf("postgres: disable link: %w", err)
	}
	row, err := q.DisableLink(ctx, db.DisableLinkParams{
		Code:           code,
		DisabledAt:     *l.DisabledAt,
		DisabledReason: string(reason),
		AggregateType:  events.AggregateLink,
		EventType:      events.TypeLinkDisabled,
		Payload:        payload,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Another request disabled it between the read and the write. Its
		// event is the one that counts; return the link as it is now.
		return getLink(ctx, q, code)
	}
	if err != nil {
		return link.Link{}, fmt.Errorf("postgres: disable link: %w", err)
	}
	return toLink(db.Link(row)), nil
}

func getLink(ctx context.Context, q *db.Queries, code string) (link.Link, error) {
	row, err := q.GetLinkByCode(ctx, code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return link.Link{}, store.ErrNotFound
		}
		return link.Link{}, fmt.Errorf("postgres: get link: %w", err)
	}
	return toLink(row), nil
}

// normalize rounds l's times the way Postgres stores timestamptz:
// microseconds, in UTC.
func normalize(l link.Link) link.Link {
	l.CreatedAt = l.CreatedAt.UTC().Truncate(time.Microsecond)
	l.ExpiresAt = roundPtr(l.ExpiresAt)
	l.DisabledAt = roundPtr(l.DisabledAt)
	return l
}

func roundPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	r := t.UTC().Truncate(time.Microsecond)
	return &r
}

// toLink converts a generated row into the domain type.
func toLink(r db.Link) link.Link {
	return link.Link{
		ID:             uint64(r.ID), // the id_range constraint keeps it positive
		Code:           r.Code,
		Custom:         r.Custom,
		URL:            r.URL,
		CreatedAt:      r.CreatedAt.UTC(),
		ExpiresAt:      utcPtr(r.ExpiresAt),
		DisabledAt:     utcPtr(r.DisabledAt),
		OwnerID:        ownerFromDB(r.OwnerID),
		DisabledReason: reasonFromDB(r.DisabledAt, r.DisabledReason),
		Targets:        targetsFromDB(r.IosURL, r.AndroidURL, r.Geo),
	}
}

// targetsFromDB reads the target columns. geo was written by geoToDB, so
// a value that doesn't parse is ignored rather than failing the read: a
// redirect falls back to the link's URL.
func targetsFromDB(ios, android *string, geo []byte) link.Targets {
	t := link.Targets{}
	if ios != nil {
		t.IOS = *ios
	}
	if android != nil {
		t.Android = *android
	}
	if len(geo) > 0 {
		_ = json.Unmarshal(geo, &t.Geo)
		if len(t.Geo) == 0 {
			t.Geo = nil
		}
	}
	return t
}

// geoToDB stores no countries as NULL.
func geoToDB(geo map[string]string) ([]byte, error) {
	if len(geo) == 0 {
		return nil, nil
	}
	return json.Marshal(geo)
}

func textToDB(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// reasonFromDB reads disabled_reason. A link disabled with no reason was
// disabled by its owner, through a release from before reasons existed.
func reasonFromDB(disabledAt *time.Time, reason *string) link.Reason {
	switch {
	case disabledAt == nil:
		return ""
	case reason == nil:
		return link.ReasonOwner
	default:
		return link.Reason(*reason)
	}
}

// LinksToCheck returns up to limit links due for a URL safety check: the
// ones never checked by the worker, then those last checked before
// checkedBefore, oldest first. Expired links are included until
// ForgetLinkChecks removes them.
func (s *Store) LinksToCheck(ctx context.Context, checkedBefore time.Time, limit int) ([]link.Link, error) {
	rows, err := db.New(s.primary).LinksToCheck(ctx, db.LinksToCheckParams{
		CheckedBefore: checkedBefore,
		RowLimit:      int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: links to check: %w", err)
	}
	links := make([]link.Link, len(rows))
	for i, r := range rows {
		links[i] = link.Link{
			ID: uint64(r.ID), Code: r.Code, URL: r.URL, ExpiresAt: utcPtr(r.ExpiresAt),
			Targets: targetsFromDB(r.IosURL, r.AndroidURL, r.Geo),
		}
	}
	return links, nil
}

// MarkLinksChecked records that the links with ids were found safe at.
func (s *Store) MarkLinksChecked(ctx context.Context, ids []uint64, at time.Time) error {
	if err := db.New(s.primary).MarkLinksChecked(ctx, db.MarkLinksCheckedParams{CheckedAt: at, Ids: toInt64s(ids)}); err != nil {
		return fmt.Errorf("postgres: mark links checked: %w", err)
	}
	return nil
}

// ForgetLinkChecks stops rescanning the links with ids.
func (s *Store) ForgetLinkChecks(ctx context.Context, ids []uint64) error {
	if err := db.New(s.primary).ForgetLinkChecks(ctx, toInt64s(ids)); err != nil {
		return fmt.Errorf("postgres: forget link checks: %w", err)
	}
	return nil
}

func toInt64s(ids []uint64) []int64 {
	out := make([]int64, len(ids))
	for i, id := range ids {
		out[i] = int64(id) // IDs are below 2^40
	}
	return out
}

// ListLinks returns up to limit links owned by ownerID, newest first,
// starting after the cursor (nil for the first page). It reads the
// primary, so a link created a moment ago is listed.
func (s *Store) ListLinks(ctx context.Context, ownerID int64, after *store.LinkCursor, limit int) ([]link.Link, error) {
	q := db.New(s.primary)
	var (
		rows []db.Link
		err  error
	)
	if after == nil {
		rows, err = q.ListLinksByOwner(ctx, db.ListLinksByOwnerParams{OwnerID: &ownerID, RowLimit: int32(limit)})
	} else {
		rows, err = q.ListLinksByOwnerBefore(ctx, db.ListLinksByOwnerBeforeParams{
			OwnerID:         &ownerID,
			BeforeCreatedAt: after.CreatedAt,
			BeforeID:        int64(after.ID), // the sequence max is far below 2^63
			RowLimit:        int32(limit),
		})
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: list links: %w", err)
	}
	links := make([]link.Link, len(rows))
	for i, r := range rows {
		links[i] = toLink(r)
	}
	return links, nil
}

// ownerToDB stores "no owner" (0) as NULL.
func ownerToDB(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

func ownerFromDB(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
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
