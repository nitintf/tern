package api

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/store"
)

const (
	defaultPageSize = 25
	maxPageSize     = 100
)

type listLinksResponse struct {
	Links []linkResponse `json:"links"`
	// NextCursor fetches the next page as ?cursor=. Empty on the last page.
	NextCursor string `json:"next_cursor,omitempty"`
}

// listLinks handles GET /links?limit=25&cursor=...: the user's links,
// newest first.
func (h *Handler) listLinks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := defaultPageSize
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageSize {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_limit", "limit must be 1 to 100")
			return
		}
		limit = n
	}
	var after *store.LinkCursor
	if v := q.Get("cursor"); v != "" {
		c, err := decodeCursor(v)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_cursor", "cursor is not valid")
			return
		}
		after = &c
	}

	u, _ := auth.UserFrom(r.Context()) // RequireUser ran
	// One extra row says whether there is another page, without a count.
	links, err := h.Store.ListLinks(r.Context(), u.ID, after, limit+1)
	if err != nil {
		h.serverError(w, r, "listing links", err)
		return
	}
	resp := listLinksResponse{Links: make([]linkResponse, 0, min(len(links), limit))}
	if len(links) > limit {
		last := links[limit-1]
		resp.NextCursor = encodeCursor(store.LinkCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		links = links[:limit]
	}
	for _, l := range links {
		resp.Links = append(resp.Links, h.toResponse(l))
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// A cursor is "<created_at in Unix microseconds>.<id>", base64url
// encoded. Clients treat it as opaque, so its format can change.
func encodeCursor(c store.LinkCursor) string {
	raw := strconv.FormatInt(c.CreatedAt.UnixMicro(), 10) + "." + strconv.FormatUint(c.ID, 10)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

var errBadCursor = errors.New("api: bad cursor")

func decodeCursor(s string) (store.LinkCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return store.LinkCursor{}, errBadCursor
	}
	ts, id, ok := strings.Cut(string(raw), ".")
	if !ok {
		return store.LinkCursor{}, errBadCursor
	}
	micros, err1 := strconv.ParseInt(ts, 10, 64)
	n, err2 := strconv.ParseUint(id, 10, 64)
	if err1 != nil || err2 != nil {
		return store.LinkCursor{}, errBadCursor
	}
	return store.LinkCursor{CreatedAt: time.UnixMicro(micros).UTC(), ID: n}, nil
}
