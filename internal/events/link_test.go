package events

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/nitintf/tern/internal/events/v1"
	"github.com/nitintf/tern/internal/link"
)

func TestLinkCreatedRoundTrip(t *testing.T) {
	created := time.Date(2026, 12, 22, 10, 0, 0, 123456000, time.UTC)
	exp := created.Add(24 * time.Hour)
	l := link.Link{ID: 1001, Code: "ejQ3f0S", URL: "https://example.com/a", CreatedAt: created, ExpiresAt: &exp}

	payload, err := LinkCreated(l)
	if err != nil {
		t.Fatal(err)
	}
	var ev eventsv1.LinkEvent
	if err := proto.Unmarshal(payload, &ev); err != nil {
		t.Fatal(err)
	}
	got := ev.GetCreated().GetLink()
	if got == nil {
		t.Fatalf("event = %v, want a LinkCreated", &ev)
	}
	if got.GetId() != l.ID || got.GetCode() != l.Code || got.GetUrl() != l.URL || got.GetCustom() {
		t.Errorf("link = %v, want %+v", got, l)
	}
	if !got.GetCreatedAt().AsTime().Equal(created) || !got.GetExpiresAt().AsTime().Equal(exp) {
		t.Errorf("times = %v, %v, want %v, %v", got.GetCreatedAt(), got.GetExpiresAt(), created, exp)
	}
	if got.DisabledAt != nil {
		t.Errorf("DisabledAt = %v, want unset for an active link", got.DisabledAt)
	}
}

func TestLinkDisabledSetsOnlyDisabled(t *testing.T) {
	now := time.Now().UTC()
	payload, err := LinkDisabled(link.Link{ID: 1, Code: "abc", DisabledAt: &now})
	if err != nil {
		t.Fatal(err)
	}
	var ev eventsv1.LinkEvent
	if err := proto.Unmarshal(payload, &ev); err != nil {
		t.Fatal(err)
	}
	if ev.GetCreated() != nil || ev.GetDisabled().GetLink().GetDisabledAt() == nil {
		t.Errorf("event = %v, want only LinkDisabled with DisabledAt set", &ev)
	}
}
