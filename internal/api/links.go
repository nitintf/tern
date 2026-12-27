package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httplog/v3"

	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/safety"
	"github.com/nitintf/tern/internal/store"
)

// maxBodyBytes caps a request body. A URL is at most 2 KB, so 8 KB is
// plenty, and a client cannot make the server read megabytes.
const maxBodyBytes = 8 << 10

type createLinkRequest struct {
	URL       string     `json:"url"`
	Alias     string     `json:"alias,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	// Device and country targets: other URLs for visitors on iOS or
	// Android, or in given countries.
	link.Targets
}

type linkResponse struct {
	Code       string     `json:"code"`
	ShortURL   string     `json:"short_url"`
	URL        string     `json:"url"`
	Custom     bool       `json:"custom"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
	// Why the link is disabled: "owner", or the reason Tern blocked it
	// ("malware", "phishing", "unwanted_software").
	DisabledReason link.Reason `json:"disabled_reason,omitempty"`
	link.Targets
}

func (h *Handler) toResponse(l link.Link) linkResponse {
	return linkResponse{
		Code:           l.Code,
		ShortURL:       h.PublicURL.JoinPath(l.Code).String(),
		URL:            l.URL,
		Custom:         l.Custom,
		Status:         l.Status(h.Now()).String(),
		CreatedAt:      l.CreatedAt,
		ExpiresAt:      l.ExpiresAt,
		DisabledAt:     l.DisabledAt,
		DisabledReason: l.DisabledReason,
		Targets:        l.Targets,
	}
}

// createLink handles POST /links.
func (h *Handler) createLink(w http.ResponseWriter, r *http.Request) {
	var req createLinkRequest
	if !httpx.DecodeJSON(w, r, &req, maxBodyBytes) {
		return
	}
	now := h.Now().UTC()

	// Validate everything before reserving an ID.
	dest, err := link.ParseURL(req.URL, h.ownHosts)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_url", err.Error())
		return
	}
	owner, _ := auth.UserFrom(r.Context()) // RequireUser ran
	l := link.Link{URL: dest, CreatedAt: now, OwnerID: owner.ID}
	if req.Alias != "" {
		alias, err := link.ParseAlias(req.Alias)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_alias", err.Error())
			return
		}
		l.Code, l.Custom = alias, true
	}
	if req.ExpiresAt != nil {
		if err := l.SetExpiry(*req.ExpiresAt, now); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_expiry", err.Error())
			return
		}
	}

	if l.Targets, err = link.ParseTargets(req.Targets, h.ownHosts); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_target", err.Error())
		return
	}
	if !h.safe(w, r, append([]string{dest}, l.Targets.URLs()...)) {
		return
	}

	// Every link gets an ID, custom ones too: it is the primary key.
	l.ID, err = h.IDs.Next(r.Context())
	if err != nil {
		if errors.Is(err, store.ErrCodeSpaceExhausted) {
			h.Log.ErrorContext(r.Context(), "code space exhausted: no new links can be created", "err", err)
			httpx.WriteError(w, http.StatusServiceUnavailable, "unavailable", "cannot create links right now")
			return
		}
		h.serverError(w, r, "reserving an ID", err)
		return
	}
	if !l.Custom {
		if l.Code, err = h.Codes.Encode(l.ID); err != nil {
			h.serverError(w, r, "encoding a short code", err)
			return
		}
	}

	created, err := h.Store.CreateLink(r.Context(), l)
	if err != nil {
		if errors.Is(err, store.ErrCodeTaken) {
			httpx.WriteError(w, http.StatusConflict, "code_taken", "that alias is already in use")
			return
		}
		h.serverError(w, r, "saving a link", err)
		return
	}

	// Added to this request's log line, not logged separately: one line
	// per request holds everything about it.
	httplog.SetAttrs(r.Context(), linkAttrs(created)...)
	httplog.SetAttrs(r.Context(),
		slog.String("link.host", hostOf(created.URL)),
		slog.Bool("link.expires", created.ExpiresAt != nil))
	w.Header().Set("Location", "/links/"+created.Code)
	httpx.WriteJSON(w, http.StatusCreated, h.toResponse(created))
}

// getLink handles GET /links/{code}.
func (h *Handler) getLink(w http.ResponseWriter, r *http.Request) {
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
	// Someone else's link answers 404, not 403, so codes cannot be probed.
	if u, _ := auth.UserFrom(r.Context()); l.OwnerID != u.ID {
		h.notFound(w)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.toResponse(l))
}

// disableLink handles DELETE /links/{code}. The row is kept, so the code
// is never reused and its click history stays readable.
func (h *Handler) disableLink(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if len(code) > link.MaxAliasLength {
		h.notFound(w)
		return
	}
	u, _ := auth.UserFrom(r.Context())
	l, err := h.Store.DisableLink(r.Context(), code, u.ID, h.Now())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			h.notFound(w)
			return
		}
		h.serverError(w, r, "disabling a link", err)
		return
	}
	httplog.SetAttrs(r.Context(), linkAttrs(l)...)
	httpx.WriteJSON(w, http.StatusOK, h.toResponse(l))
}

// safeCheckTimeout bounds the Safe Browsing call when creating a link.
// It usually answers in under 100ms.
const safeCheckTimeout = 2 * time.Second

// safe checks a link's URLs, its own and its targets', against Safe
// Browsing, and answers 422 and returns false when one is listed. When Safe Browsing can't be reached the link
// is created anyway, unchecked: refusing every link while Google is down
// would be worse, and the worker checks links it has not checked yet
// within a minute.
func (h *Handler) safe(w http.ResponseWriter, r *http.Request, urls []string) bool {
	if h.Safety == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(r.Context(), safeCheckTimeout)
	defer cancel()
	unsafe, err := h.Safety.Check(ctx, urls)
	if err != nil {
		h.Log.WarnContext(r.Context(), "safe browsing check failed; creating the link unchecked", "err", err)
		httplog.SetAttrs(r.Context(), slog.Bool("link.unchecked", true))
		return true
	}
	reason, bad := safety.Worst(unsafe)
	if bad == "" {
		return true
	}
	httplog.SetAttrs(r.Context(), slog.String("link.blocked", string(reason)), slog.String("link.host", hostOf(bad)))
	httpx.WriteError(w, http.StatusUnprocessableEntity, "unsafe_url",
		"Google Safe Browsing lists this URL as "+describe(reason)+", so it can't be shortened")
	return false
}

// describe names a block reason for people.
func describe(r link.Reason) string {
	switch r {
	case link.ReasonPhishing:
		return "phishing"
	case link.ReasonMalware:
		return "malware"
	case link.ReasonUnwanted:
		return "unwanted software"
	default:
		return "unsafe"
	}
}

func (h *Handler) notFound(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusNotFound, "not_found", "no link with that code")
}

// serverError puts err on the request's log line, which is logged at
// error level because of the 500, and sends a generic message. The
// client never sees err itself: it can contain database details.
func (h *Handler) serverError(w http.ResponseWriter, r *http.Request, msg string, err error) {
	_ = httplog.SetError(r.Context(), fmt.Errorf("%s: %w", msg, err))
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}

func linkAttrs(l link.Link) []slog.Attr {
	return []slog.Attr{
		slog.String("link.code", l.Code),
		slog.Uint64("link.id", l.ID),
		slog.Bool("link.custom", l.Custom),
	}
}

// hostOf returns only the host of a destination URL, for logging. Paths
// and query strings can carry tokens or personal data.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
