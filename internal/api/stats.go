package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/nitintf/tern/internal/analytics"
	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/store"
)

// StatsReader answers click stats. *analytics.Reader implements it.
type StatsReader interface {
	Stats(ctx context.Context, q analytics.Query) (analytics.Stats, error)
}

// maxBreakdownLimit is the most rows a breakdown can have: the dashboard's
// "view all".
const maxBreakdownLimit = 100

// statsQuery reads the query string:
//
//	interval  24h, 7d, 30d (default), 90d, 1y or all
//	tz        an IANA time zone for days and hours, such as Asia/Kolkata
//	limit     rows per breakdown, 1 to 100, default 10
//	country, device, browser, os, referrer, trigger, destination, link
//	          keep only clicks with that value; (none) for no value
//
// days=7, 30 or 90 is still read, from before interval existed. It
// returns the error code and message for a bad value.
func statsQuery(r *http.Request, linkScope bool) (analytics.Query, string, string) {
	v := r.URL.Query()
	q := analytics.Query{Interval: analytics.Last30Days, Filters: map[analytics.Dimension]string{}}

	switch iv := analytics.Interval(v.Get("interval")); {
	case iv != "":
		if !slices.Contains(analytics.Intervals, iv) {
			return q, "invalid_interval", "interval must be one of 24h, 7d, 30d, 90d, 1y, all"
		}
		q.Interval = iv
	case v.Get("days") != "":
		iv := analytics.Interval(v.Get("days") + "d")
		if !slices.Contains(analytics.Intervals, iv) {
			return q, "invalid_interval", "days must be 7, 30 or 90"
		}
		q.Interval = iv
	}

	if tz := v.Get("tz"); tz != "" {
		loc, err := time.LoadLocation(tz)
		if err != nil || tz == "Local" {
			return q, "invalid_tz", "tz must be an IANA time zone, such as Europe/Berlin"
		}
		q.Location = loc
	}

	if l := v.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > maxBreakdownLimit {
			return q, "invalid_limit", "limit must be a whole number from 1 to " + strconv.Itoa(maxBreakdownLimit)
		}
		q.Limit = n
	}

	for _, d := range analytics.Dimensions {
		if !v.Has(string(d)) || (d == analytics.DimLink && linkScope) {
			continue
		}
		val := v.Get(string(d))
		if val == "" || len(val) > 2048 {
			return q, "invalid_filter", string(d) + " must be 1 to 2048 characters; use (none) for no value"
		}
		q.Filters[d] = val
	}
	return q, "", ""
}

// allStats handles GET /stats: clicks on all of the user's links.
func (h *Handler) allStats(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	h.writeStats(w, r, u.ID, 0)
}

// linkStats handles GET /links/{code}/stats.
func (h *Handler) linkStats(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if len(code) > link.MaxAliasLength {
		h.notFound(w)
		return
	}
	l, err := h.Store.GetLinkByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			h.notFound(w)
			return
		}
		h.serverError(w, r, "reading a link", err)
		return
	}
	u, _ := auth.UserFrom(r.Context())
	if l.OwnerID != u.ID {
		h.notFound(w)
		return
	}
	h.writeStats(w, r, u.ID, l.ID)
}

func (h *Handler) writeStats(w http.ResponseWriter, r *http.Request, ownerID int64, linkID uint64) {
	q, code, msg := statsQuery(r, linkID != 0)
	if code != "" {
		httpx.WriteError(w, http.StatusBadRequest, code, msg)
		return
	}
	q.OwnerID, q.LinkID = ownerID, linkID
	st, err := h.Stats.Stats(r.Context(), q)
	if err != nil {
		h.serverError(w, r, "reading stats", err)
		return
	}
	// Clicks arrive within seconds; a minute in the browser is fine.
	w.Header().Set("Cache-Control", "private, max-age=60")
	httpx.WriteJSON(w, http.StatusOK, st)
}
