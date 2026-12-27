// Package clicks records each redirect as a click event on Kafka.
//
// The redirect service calls Publisher.Record after answering a 302. It
// never waits on Kafka: records are buffered and sent in batches in the
// background, and when the buffer is full the click is dropped and
// counted. A redirect is never slower because analytics is.
package clicks

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventsv1 "github.com/nitintf/tern/internal/events/v1"
)

// Limits on what a click carries, so one request cannot make a huge event.
const (
	maxUserAgent = 512
	maxReferrer  = 1024
	maxPlace     = 128
)

// Click is one redirect served.
type Click struct {
	ID         uuid.UUID
	OccurredAt time.Time
	Code       string
	LinkID     uint64
	OwnerID    int64
	Referrer   string
	UserAgent  string
	Country    string // ISO 3166-1 alpha-2, or empty
	Visitor    []byte // from Visitor
	// Trigger is TriggerQR for a QR code scan, TriggerLink otherwise.
	Trigger string
	// Destination is where the visitor was sent.
	Destination string
	// City and Region come from the CDN, like Country; empty if unknown.
	City   string
	Region string
}

// How a link was opened.
const (
	TriggerLink = "link"
	TriggerQR   = "qr"
)

// Encode turns c into the tern.clicks message (contracts/events/v1/click.proto).
func Encode(c Click) ([]byte, error) {
	return proto.Marshal(&eventsv1.Click{
		Id:          c.ID.String(),
		OccurredAt:  timestamppb.New(c.OccurredAt),
		Code:        c.Code,
		LinkId:      c.LinkID,
		OwnerId:     c.OwnerID,
		Referrer:    truncate(c.Referrer, maxReferrer),
		UserAgent:   truncate(c.UserAgent, maxUserAgent),
		Country:     c.Country,
		Visitor:     c.Visitor,
		Trigger:     c.Trigger,
		Destination: truncate(c.Destination, maxReferrer),
		City:        truncate(c.City, maxPlace),
		Region:      truncate(c.Region, maxPlace),
	})
}

// Decode reads a tern.clicks message.
func Decode(b []byte) (Click, error) {
	var m eventsv1.Click
	if err := proto.Unmarshal(b, &m); err != nil {
		return Click{}, fmt.Errorf("clicks: decode: %w", err)
	}
	id, err := uuid.Parse(m.GetId())
	if err != nil {
		return Click{}, fmt.Errorf("clicks: decode: id: %w", err)
	}
	return Click{
		ID:          id,
		OccurredAt:  m.GetOccurredAt().AsTime(),
		Code:        m.GetCode(),
		LinkID:      m.GetLinkId(),
		OwnerID:     m.GetOwnerId(),
		Referrer:    m.GetReferrer(),
		UserAgent:   m.GetUserAgent(),
		Country:     m.GetCountry(),
		Visitor:     m.GetVisitor(),
		Trigger:     cmp.Or(m.GetTrigger(), TriggerLink),
		Destination: m.GetDestination(),
		City:        m.GetCity(),
		Region:      m.GetRegion(),
	}, nil
}

// Visitor returns 16 bytes that are the same for one IP address and user
// agent on one UTC day, and different otherwise. Counting distinct values
// counts unique visitors per day. The IP itself is never stored, and
// because the hash is keyed and changes daily, it cannot be reversed by
// hashing every IP address, nor used to follow someone across days.
func Visitor(key []byte, at time.Time, ip, userAgent string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(at.UTC().Format(time.DateOnly)))
	m.Write([]byte{0})
	m.Write([]byte(ip))
	m.Write([]byte{0})
	m.Write([]byte(userAgent))
	return m.Sum(nil)[:16]
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Publisher sends clicks to Kafka without blocking.
type Publisher struct {
	client  *kgo.Client
	log     *slog.Logger
	dropped atomic.Int64
	failed  atomic.Int64
}

// NewPublisher returns a Publisher that sends through client, a producer
// from kafkax.NewProducer.
func NewPublisher(client *kgo.Client, log *slog.Logger) *Publisher {
	return &Publisher{client: client, log: log}
}

// Record queues c to be sent and returns at once. If too many clicks are
// already waiting (Kafka is down or slow), c is dropped.
func (p *Publisher) Record(c Click) {
	b, err := Encode(c)
	if err != nil {
		p.log.Error("click not encoded", "err", err)
		return
	}
	p.client.TryProduce(context.Background(), &kgo.Record{Value: b}, func(_ *kgo.Record, err error) {
		if err == nil {
			return
		}
		// Counted, and logged at most once per power of two, so a Kafka
		// outage does not flood the log.
		var n int64
		if errors.Is(err, kgo.ErrMaxBuffered) {
			n = p.dropped.Add(1)
		} else {
			n = p.failed.Add(1)
		}
		if n&(n-1) == 0 {
			p.log.Warn("clicks not recorded", "err", err, "dropped_total", p.dropped.Load(), "failed_total", p.failed.Load())
		}
	})
}

// Close sends what is buffered, waiting up to timeout, then closes the
// client.
func (p *Publisher) Close(timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := p.client.Flush(ctx); err != nil {
		p.log.Warn("clicks not flushed before shutdown", "err", err)
	}
	p.client.Close()
	if d, f := p.dropped.Load(), p.failed.Load(); d+f > 0 {
		p.log.Warn("clicks lost while running", "dropped", d, "failed", f)
	}
}
