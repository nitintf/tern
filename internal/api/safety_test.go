package api

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/nitintf/tern/internal/link"
)

func TestCreateRefusesUnsafeURL(t *testing.T) {
	s := newTestServer(t)
	s.safety.unsafe = map[string]link.Reason{"https://phish.example/login": link.ReasonPhishing}

	rr := s.do(t, http.MethodPost, "/links", `{"url":"https://phish.example/login"}`)
	if rr.Code != http.StatusUnprocessableEntity || !strings.Contains(rr.Body.String(), `"unsafe_url"`) {
		t.Fatalf("got %d %s, want 422 unsafe_url", rr.Code, rr.Body)
	}
	if !strings.Contains(rr.Body.String(), "phishing") {
		t.Errorf("body %s doesn't say why", rr.Body)
	}
	if len(s.store.links) != 0 || s.ids.next != 0 {
		t.Errorf("an unsafe link used an ID or was saved")
	}
}

func TestCreateWhenSafeBrowsingIsDown(t *testing.T) {
	s := newTestServer(t)
	s.safety.err = errors.New("connection refused")

	rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.org/"}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("got %d %s; a Safe Browsing outage should not stop link creation", rr.Code, rr.Body)
	}
	if !strings.Contains(s.logs.String(), `"link.unchecked":true`) {
		t.Errorf("the request log doesn't say the link went unchecked:\n%s", s.logs)
	}
}

func TestDisabledReasonInResponse(t *testing.T) {
	s := newTestServer(t)
	if rr := s.do(t, http.MethodPost, "/links", `{"url":"https://example.org/","alias":"off"}`); rr.Code != http.StatusCreated {
		t.Fatal(rr.Body)
	}
	rr := s.do(t, http.MethodDelete, "/links/off", "")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"disabled_reason":"owner"`) {
		t.Fatalf("got %d %s, want disabled_reason owner", rr.Code, rr.Body)
	}
}
