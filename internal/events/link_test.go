package events

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/timestamppb"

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
	want := &eventsv1.LinkEvent{Event: &eventsv1.LinkEvent_Created{Created: &eventsv1.LinkCreated{
		Link: &eventsv1.Link{
			Id:        1001,
			Code:      "ejQ3f0S",
			Url:       "https://example.com/a",
			CreatedAt: timestamppb.New(created),
			ExpiresAt: timestamppb.New(exp),
			// DisabledAt unset: the link is active.
		},
	}}}
	// protocmp teaches cmp to compare protobuf messages field by field.
	if diff := cmp.Diff(want, &ev, protocmp.Transform()); diff != "" {
		t.Errorf("event mismatch (-want +got):\n%s", diff)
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
