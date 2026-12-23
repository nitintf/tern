// Package idempotency makes retried requests safe.
//
// A client that gets no response (a timeout, a dropped connection) cannot
// tell whether its request worked. If it retries a POST, it may create a
// second link. To avoid that, the client generates a random key once per
// action and sends it on every attempt:
//
//	Idempotency-Key: 0190f6a4-...
//
// The first request with a key runs normally, and its response is stored.
// A retry with the same key gets the stored response, with the header
// Idempotent-Replayed: true, and nothing runs twice. This is how Stripe's
// API works.
//
// Requests without the header are not affected.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/httplog/v3"

	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/store"
)

const (
	// Header is the request header that carries the key.
	Header = "Idempotency-Key"
	// ReplayedHeader is set on responses that were replayed from a key.
	ReplayedHeader = "Idempotent-Replayed"

	// TTL is how long a key is remembered. After it, the key is free
	// again, and the worker deletes it.
	TTL = 24 * time.Hour
	// abandonAfter is when a key whose request never finished (the
	// process crashed mid-request) may be taken over by a retry. It must
	// be longer than any request can run.
	abandonAfter = time.Minute

	maxKeyLength  = 255
	maxBodyToHash = 64 << 10
)

// Store is what the middleware needs. *postgres.Store implements it.
type Store interface {
	ClaimIdempotencyKey(ctx context.Context, key string, requestHash []byte, now time.Time) (bool, error)
	GetIdempotencyKey(ctx context.Context, key string) (store.IdempotencyRecord, error)
	SaveIdempotencyResponse(ctx context.Context, rec store.IdempotencyRecord) error
	DeleteIdempotencyKey(ctx context.Context, key string, createdAt time.Time) error
}

// Middleware applies idempotency keys to the routes it wraps. now is the
// clock; nil means time.Now.
//
// scope returns who the request is from, such as the user ID. Keys are
// stored per scope, so two users who pick the same key never see each
// other's responses. Nil means one shared scope, which is only safe when
// there is a single caller.
func Middleware(st Store, now func() time.Time, scope func(*http.Request) string) func(http.Handler) http.Handler {
	if now == nil {
		now = time.Now
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(Header)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			if len(key) > maxKeyLength {
				httpx.WriteError(w, http.StatusBadRequest, "invalid_idempotency_key", "Idempotency-Key is longer than 255 characters")
				return
			}
			hash, err := hashRequest(r)
			if err != nil {
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "too_large", "request body is too large")
				return
			}
			httplog.SetAttrs(r.Context(), httplogAttr(key))
			if scope != nil {
				key = scope(r) + ":" + key
			}

			claimed, err := claim(r.Context(), st, key, hash, now)
			if err != nil {
				serverError(w, r, err)
				return
			}
			if !claimed {
				answerRetry(w, r, st, key, hash)
				return
			}
			runAndSave(w, r, next, st, key, hash)
		})
	}
}

// claim takes the key for this request. A key past its TTL, or one whose
// request was abandoned, is deleted and claimed again.
func claim(ctx context.Context, st Store, key string, hash []byte, now func() time.Time) (bool, error) {
	t := now().UTC().Truncate(time.Microsecond)
	ok, err := st.ClaimIdempotencyKey(ctx, key, hash, t)
	if err != nil || ok {
		return ok, err
	}
	rec, err := st.GetIdempotencyKey(ctx, key)
	if errors.Is(err, store.ErrNotFound) {
		return st.ClaimIdempotencyKey(ctx, key, hash, t) // deleted meanwhile
	}
	if err != nil {
		return false, err
	}
	expired := t.Sub(rec.CreatedAt) > TTL
	abandoned := !rec.Done && t.Sub(rec.CreatedAt) > abandonAfter
	if !expired && !abandoned {
		return false, nil
	}
	if err := st.DeleteIdempotencyKey(ctx, key, rec.CreatedAt); err != nil {
		return false, err
	}
	return st.ClaimIdempotencyKey(ctx, key, hash, t)
}

// answerRetry responds to a request whose key was already claimed.
func answerRetry(w http.ResponseWriter, r *http.Request, st Store, key string, hash []byte) {
	rec, err := st.GetIdempotencyKey(r.Context(), key)
	if err != nil {
		serverError(w, r, err)
		return
	}
	switch {
	case !bytes.Equal(rec.RequestHash, hash):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "idempotency_key_reused",
			"this Idempotency-Key was used for a different request")
	case !rec.Done:
		w.Header().Set("Retry-After", "1")
		httpx.WriteError(w, http.StatusConflict, "idempotency_in_progress",
			"a request with this Idempotency-Key is still running; retry shortly")
	default:
		if rec.ContentType != "" {
			w.Header().Set("Content-Type", rec.ContentType)
		}
		if rec.Location != "" {
			w.Header().Set("Location", rec.Location)
		}
		w.Header().Set(ReplayedHeader, "true")
		w.WriteHeader(rec.StatusCode)
		_, _ = w.Write(rec.Body)
	}
}

// runAndSave runs the request, then stores its response for retries. A
// server error is not stored: the key is released so a retry can try
// again. Client errors (400, 409...) are stored, because retrying the same
// request would get the same answer.
func runAndSave(w http.ResponseWriter, r *http.Request, next http.Handler, st Store, key string, hash []byte) {
	rec := &recorder{header: http.Header{}, status: http.StatusOK}
	next.ServeHTTP(rec, r)

	// Saving must happen even if the client has gone: use a context that
	// is not cancelled with the request.
	ctx := context.WithoutCancel(r.Context())
	if rec.status >= 500 {
		saved, err := st.GetIdempotencyKey(ctx, key)
		if err == nil {
			err = st.DeleteIdempotencyKey(ctx, key, saved.CreatedAt)
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			httplog.SetAttrs(r.Context(), httplogErr(err))
		}
	} else {
		err := st.SaveIdempotencyResponse(ctx, store.IdempotencyRecord{
			Key:         key,
			RequestHash: hash,
			StatusCode:  rec.status,
			ContentType: rec.header.Get("Content-Type"),
			Location:    rec.header.Get("Location"),
			Body:        rec.body.Bytes(),
		})
		if err != nil {
			// The client still gets its response; a retry would see the
			// key in progress until abandonAfter. Log it.
			httplog.SetAttrs(r.Context(), httplogErr(err))
		}
	}

	for k, v := range rec.header {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.status)
	_, _ = w.Write(rec.body.Bytes())
}

// hashRequest returns a SHA-256 of the method, path and body, and puts
// the body back for the handler to read.
func hashRequest(r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyToHash+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBodyToHash {
		return nil, errors.New("body too large")
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	h := sha256.New()
	h.Write([]byte(r.Method + " " + r.URL.Path + "\n"))
	h.Write(body)
	return h.Sum(nil), nil
}

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	_ = httplog.SetError(r.Context(), err)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}

// recorder buffers a handler's response so it can be stored before it is
// sent.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }
func (r *recorder) WriteHeader(status int)      { r.status = status }
