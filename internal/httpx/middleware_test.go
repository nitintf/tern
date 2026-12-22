package httpx

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/nitintf/tern/internal/logging"
)

func newTestRouter(buf *bytes.Buffer) http.Handler {
	r := NewRouter(logging.New(buf, true, slog.LevelDebug), RouterOptions{
		JSONLogs: true, Timeout: time.Second, MaxInFlight: 10,
	})
	r.Get("/ok", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Deadline(); !ok {
			http.Error(w, "no deadline", http.StatusInternalServerError)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]string{"ok": "yes"})
	})
	r.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
	return r
}

func get(t *testing.T, h http.Handler, path string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func lastLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var line map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &line); err != nil {
		t.Fatalf("log line is not JSON: %q", buf.String())
	}
	return line
}

func TestRequestIsLoggedWithItsID(t *testing.T) {
	var buf bytes.Buffer
	rr := get(t, newTestRouter(&buf), "/ok", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rr.Code, rr.Body)
	}
	id := rr.Header().Get(middleware.RequestIDHeader)
	if len(id) != 36 {
		t.Fatalf("request ID = %q, want a UUID", id)
	}
	line := lastLine(t, &buf)
	if line["request_id"] != id || line["http.response.status_code"] != float64(200) || line["url.path"] != "/ok" {
		t.Errorf("log line = %v", line)
	}
}

func TestClientIPIgnoresForwardedForWithoutTrustedProxy(t *testing.T) {
	var buf bytes.Buffer
	get(t, newTestRouter(&buf), "/ok", map[string]string{"X-Forwarded-For": "1.2.3.4"})
	if ip := lastLine(t, &buf)["client.address"]; ip != "192.0.2.1" { // httptest's default peer
		t.Errorf("client.address = %v, want the TCP peer, not the header", ip)
	}
}

func TestIncomingRequestIDIsIgnored(t *testing.T) {
	var buf bytes.Buffer
	rr := get(t, newTestRouter(&buf), "/ok", map[string]string{middleware.RequestIDHeader: "chosen-by-client"})
	if got := rr.Header().Get(middleware.RequestIDHeader); got == "chosen-by-client" {
		t.Error("client chose its own request ID")
	}
}

func TestRateLimit(t *testing.T) {
	var buf bytes.Buffer
	r := NewRouter(logging.New(&buf, true, slog.LevelDebug), RouterOptions{
		JSONLogs: true, Timeout: time.Second, MaxInFlight: 10, RateLimit: 2,
	})
	r.Get("/ok", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	for i, want := range []int{204, 204, 429} {
		rr := get(t, r, "/ok", nil)
		if rr.Code != want {
			t.Fatalf("request %d: status = %d, want %d", i+1, rr.Code, want)
		}
		if want == 429 {
			var body ErrorBody
			if json.Unmarshal(rr.Body.Bytes(), &body) != nil || body.Error.Code != "rate_limited" || rr.Header().Get("Retry-After") == "" {
				t.Errorf("429 response: headers %v, body %s", rr.Header(), rr.Body)
			}
		}
	}
	// A spoofed X-Forwarded-For must not get a fresh allowance.
	if rr := get(t, r, "/ok", map[string]string{"X-Forwarded-For": "9.9.9.9"}); rr.Code != 429 {
		t.Errorf("X-Forwarded-For bypassed the limit: status %d", rr.Code)
	}
}

func TestPanicBecomesLogged500(t *testing.T) {
	var buf bytes.Buffer
	rr := get(t, newTestRouter(&buf), "/panic", nil)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
	line := lastLine(t, &buf)
	if line["severity_text"] != "ERROR" || !strings.Contains(line["exception.stacktrace"].(string), "boom") {
		t.Errorf("panic not logged with its stack: %v", line)
	}
}

func TestHealthzIsNotLogged(t *testing.T) {
	var buf bytes.Buffer
	if rr := get(t, newTestRouter(&buf), "/healthz", nil); rr.Code != http.StatusOK {
		t.Errorf("healthz = %d", rr.Code)
	}
	if buf.Len() != 0 {
		t.Errorf("healthz was logged: %s", buf.String())
	}
}

func TestNotFoundIsJSON(t *testing.T) {
	var buf bytes.Buffer
	rr := get(t, newTestRouter(&buf), "/nope", nil)
	var body ErrorBody
	if rr.Code != http.StatusNotFound || json.Unmarshal(rr.Body.Bytes(), &body) != nil || body.Error.Code != "not_found" {
		t.Errorf("status = %d, body %s", rr.Code, rr.Body)
	}
}
