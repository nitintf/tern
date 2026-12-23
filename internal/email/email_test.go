package email

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var data = MagicLinkData{Email: "ann@example.com", URL: "https://app.example/verify?token=T0K&x=1", Code: "482913", ValidMinutes: 15}

func TestRender(t *testing.T) {
	for _, tmpl := range Templates() {
		r, err := Render(tmpl, data)
		if err != nil {
			t.Fatalf("%s: %v", tmpl, err)
		}
		if !strings.HasPrefix(r.Subject, "482913 ") {
			t.Errorf("%s subject = %q", tmpl, r.Subject)
		}
		// & in the URL is escaped in the HTML attribute, not in the text.
		if !strings.Contains(r.HTML, `href="https://app.example/verify?token=T0K&amp;x=1"`) {
			t.Errorf("%s: HTML lacks the escaped link", tmpl)
		}
		for _, want := range []string{data.URL, "482913", "15 minutes", "ann@example.com"} {
			if !strings.Contains(r.Text, want) {
				t.Errorf("%s: text lacks %q", tmpl, want)
			}
		}
		if strings.Contains(r.HTML+r.Text, "{{") {
			t.Errorf("%s: an unfilled template action is left", tmpl)
		}
	}
}

func TestRenderRefusesUnsafeURL(t *testing.T) {
	d := data
	d.URL = "javascript:alert(1)"
	r, err := Render(SignIn, d)
	if err != nil {
		t.Fatal(err)
	}
	// The link text may show it; no href may hold it.
	if strings.Contains(r.HTML, `href="javascript:`) || !strings.Contains(r.HTML, `href="#ZgotmplZ"`) {
		t.Error("a javascript: URL reached an href")
	}
}

func TestResendRetriesServerErrors(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key" || r.Header.Get("Idempotency-Key") != "k1" {
			t.Errorf("headers = %v", r.Header)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["from"] != "Tern <t@example.com>" || body["subject"] != "482913 is your Tern sign-in code" {
			t.Errorf("body = %v", body)
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"id":"x"}`))
	}))
	defer srv.Close()

	s, err := New(Config{Driver: DriverResend, From: "Tern <t@example.com>", ResendAPIKey: "key", ResendURL: srv.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.(*resend).backoff = time.Millisecond
	if err := s.Send(context.Background(), Message{To: "ann@example.com", Template: SignIn, Data: data, IdempotencyKey: "k1"}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Errorf("calls = %d, want 2", calls.Load())
	}
}

func TestResendDoesNotRetryBadRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"name":"validation_error","message":"bad from"}`))
	}))
	defer srv.Close()
	s, _ := New(Config{Driver: DriverResend, From: "t@example.com", ResendAPIKey: "key", ResendURL: srv.URL}, nil)
	err := s.Send(context.Background(), Message{To: "ann@example.com", Template: SignUp, Data: data})
	if err == nil || !strings.Contains(err.Error(), "validation_error") || calls.Load() != 1 {
		t.Errorf("err = %v after %d calls, want one validation_error", err, calls.Load())
	}
}
