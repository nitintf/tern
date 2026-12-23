package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/nitintf/tern/internal/analytics"
	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/store"
)

// StatsReader answers click stats. *analytics.Reader implements it.
type StatsReader interface {
	Stats(ctx context.Context, s analytics.Scope) (analytics.Stats, error)
}

// maxStatsDays is the longest period stats cover.
const maxStatsDays = 365

// statsDays reads ?days=, 30 when missing.
func statsDays(r *http.Request) (int, bool) {
	v := r.URL.Query().Get("days")
	if v == "" {
		return 30, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > maxStatsDays {
		return 0, false
	}
	return n, true
}

// allStats handles GET /stats?days=30: clicks on all of the user's links.
func (h *Handler) allStats(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	h.writeStats(w, r, analytics.Scope{OwnerID: u.ID})
}

// linkStats handles GET /links/{code}/stats?days=30.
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
	h.writeStats(w, r, analytics.Scope{OwnerID: u.ID, LinkID: l.ID})
}

func (h *Handler) writeStats(w http.ResponseWriter, r *http.Request, s analytics.Scope) {
	days, ok := statsDays(r)
	if !ok {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_days", "days must be a whole number from 1 to "+strconv.Itoa(maxStatsDays))
		return
	}
	s.Days = days
	st, err := h.Stats.Stats(r.Context(), s)
	if err != nil {
		h.serverError(w, r, "reading stats", err)
		return
	}
	// Clicks arrive within seconds; a minute in the browser is fine.
	w.Header().Set("Cache-Control", "private, max-age=60")
	httpx.WriteJSON(w, http.StatusOK, st)
}
