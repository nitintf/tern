// Package events builds the messages Tern publishes to Kafka through the
// outbox.
//
// The messages themselves are defined in contracts/events/v1/link.proto,
// the contract every consumer reads, and generated into the eventsv1
// package. This package only turns domain types into those messages.
package events

import (
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventsv1 "github.com/nitintf/tern/internal/events/v1"
	"github.com/nitintf/tern/internal/link"
)

// AggregateLink is the outbox aggregatetype for link events. Debezium
// routes them to the topic tern.link.
const AggregateLink = "link"

// Event type names, stored in the outbox type column and sent as the
// eventType Kafka header, so tools can filter without decoding the payload.
const (
	TypeLinkCreated  = "link.created"
	TypeLinkDisabled = "link.disabled"
)

// LinkCreated encodes the event published when l is saved.
func LinkCreated(l link.Link) ([]byte, error) {
	return proto.Marshal(&eventsv1.LinkEvent{
		Event: &eventsv1.LinkEvent_Created{Created: &eventsv1.LinkCreated{Link: toProto(l)}},
	})
}

// LinkDisabled encodes the event published when l is first disabled.
func LinkDisabled(l link.Link) ([]byte, error) {
	return proto.Marshal(&eventsv1.LinkEvent{
		Event: &eventsv1.LinkEvent_Disabled{Disabled: &eventsv1.LinkDisabled{Link: toProto(l)}},
	})
}

func toProto(l link.Link) *eventsv1.Link {
	return &eventsv1.Link{
		Id:             l.ID,
		Code:           l.Code,
		Custom:         l.Custom,
		Url:            l.URL,
		CreatedAt:      timestamppb.New(l.CreatedAt),
		ExpiresAt:      optionalTime(l.ExpiresAt),
		DisabledAt:     optionalTime(l.DisabledAt),
		OwnerId:        l.OwnerID,
		DisabledReason: string(l.DisabledReason),
		IosUrl:         l.Targets.IOS,
		AndroidUrl:     l.Targets.Android,
		Geo:            l.Targets.Geo,
	}
}

// optionalTime leaves the field unset for a nil time, which consumers read
// as "never expires" or "not disabled".
func optionalTime(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}
