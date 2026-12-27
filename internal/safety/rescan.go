package safety

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/store"
)

// Store is what the Rescanner needs. *postgres.Store implements it.
type Store interface {
	LinksToCheck(ctx context.Context, checkedBefore time.Time, limit int) ([]link.Link, error)
	MarkLinksChecked(ctx context.Context, ids []uint64, at time.Time) error
	ForgetLinkChecks(ctx context.Context, ids []uint64) error
	// BlockLink disables a link for reason and publishes link.disabled,
	// which makes the worker purge it from every cache.
	BlockLink(ctx context.Context, code string, reason link.Reason, now time.Time) (link.Link, error)
}

// Rescanner checks active links' URLs again; the worker calls RunOnce on
// a schedule. Each run takes one batch: links never checked by the
// worker first (new ones, including any the API could not check), then
// those checked longest ago, if more than RecheckAfter ago.
type Rescanner struct {
	Store   Store
	Checker Checker
	Log     *slog.Logger

	// RecheckAfter is how long a URL found safe stays unchecked.
	RecheckAfter time.Duration
	// BatchSize is how many links one run checks; 0 means MaxURLs, which
	// is one Safe Browsing request.
	BatchSize int

	// Now returns the current time. Tests set it; nil means time.Now.
	Now func() time.Time
}

// RunOnce checks one batch of links and blocks the unsafe ones. On a
// Safe Browsing error nothing is marked checked, so the next run tries
// the same links again.
func (r *Rescanner) RunOnce(ctx context.Context) error {
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	batch := r.BatchSize
	if batch <= 0 {
		batch = MaxURLs
	}
	start := now()

	links, err := r.Store.LinksToCheck(ctx, start.Add(-r.RecheckAfter), batch)
	if err != nil || len(links) == 0 {
		return err
	}

	// Expired links can't redirect again: stop watching them.
	var expired, live []uint64
	var urls []string
	for _, l := range links {
		if l.ExpiresAt != nil && !start.Before(*l.ExpiresAt) {
			expired = append(expired, l.ID)
			continue
		}
		urls = append(urls, l.URL)
		urls = append(urls, l.Targets.URLs()...)
	}
	if len(expired) > 0 {
		if err := r.Store.ForgetLinkChecks(ctx, expired); err != nil {
			return err
		}
	}
	if len(urls) == 0 {
		return nil
	}

	unsafe, err := r.Checker.Check(ctx, urls)
	if err != nil {
		return err
	}

	blocked := 0
	for _, l := range links {
		if l.ExpiresAt != nil && !start.Before(*l.ExpiresAt) {
			continue
		}
		found := map[string]link.Reason{}
		for _, u := range append([]string{l.URL}, l.Targets.URLs()...) {
			if r, ok := unsafe[u]; ok {
				found[u] = r
			}
		}
		reason, bad := Worst(found)
		if bad == "" {
			live = append(live, l.ID)
			continue
		}
		// BlockLink also removes its link_checks row.
		if _, err := r.Store.BlockLink(ctx, l.Code, reason, now()); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		blocked++
		r.Log.WarnContext(ctx, "link blocked: destination is unsafe",
			"link.code", l.Code, "link.id", l.ID, "reason", string(reason))
	}
	if len(live) > 0 {
		if err := r.Store.MarkLinksChecked(ctx, live, start); err != nil {
			return err
		}
	}
	r.Log.InfoContext(ctx, "links checked", "checked", len(urls), "blocked", blocked, "expired", len(expired),
		"took", time.Since(start).Round(time.Millisecond))
	return nil
}
