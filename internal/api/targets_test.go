package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nitintf/tern/internal/link"
)

func TestCreateWithTargets(t *testing.T) {
	s := newTestServer(t)
	rr := s.do(t, http.MethodPost, "/links",
		`{"url":"https://example.org/","ios":"https://apps.apple.com/app/id1","geo":{"de":"https://example.de/"}}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("got %d %s", rr.Code, rr.Body)
	}
	body := rr.Body.String()
	if !strings.Contains(body, `"ios":"https://apps.apple.com/app/id1"`) || !strings.Contains(body, `"geo":{"DE":"https://example.de/"}`) {
		t.Errorf("response %s lacks the targets", body)
	}

	for _, bad := range []string{
		`{"url":"https://example.org/","android":"javascript:alert(1)"}`,
		`{"url":"https://example.org/","geo":{"Germany":"https://example.de/"}}`,
	} {
		if rr := s.do(t, http.MethodPost, "/links", bad); rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "invalid_target") {
			t.Errorf("%s: got %d %s, want 400 invalid_target", bad, rr.Code, rr.Body)
		}
	}
}

func TestCreateRefusesUnsafeTarget(t *testing.T) {
	s := newTestServer(t)
	s.safety.unsafe = map[string]link.Reason{"https://bad.example/apk": link.ReasonMalware}
	rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.org/","android":"https://bad.example/apk"}`)
	if rr.Code != http.StatusUnprocessableEntity || !strings.Contains(rr.Body.String(), "malware") {
		t.Fatalf("got %d %s, want 422 for an unsafe target", rr.Code, rr.Body)
	}
}
