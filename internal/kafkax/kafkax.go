// Package kafkax holds the Kafka (Redpanda) client setup every Tern
// binary shares, on franz-go, and the consume loop the worker runs.
package kafkax

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// NewProducer returns a client for fire-and-forget publishing to topic.
//
// It is tuned for clicks, where losing a few is fine and slowing a
// redirect is not: records wait up to linger to be sent in batches, only
// the partition leader has to acknowledge them, and at most maxBuffered
// wait in memory. Past that, TryProduce fails at once instead of blocking.
func NewProducer(brokers []string, topic string, maxBuffered int) (*kgo.Client, error) {
	return kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.DefaultProduceTopic(topic),
		kgo.ProducerLinger(20*time.Millisecond),
		kgo.RequiredAcks(kgo.LeaderAck()),
		kgo.DisableIdempotentWrite(), // required with LeaderAck
		kgo.MaxBufferedRecords(maxBuffered),
		kgo.ProducerBatchCompression(kgo.Lz4Compression()),
		kgo.AllowAutoTopicCreation(),
	)
}

// NewConsumer returns a client in consumer group group, reading topic.
// Offsets are committed by Consume, only after a batch is handled, so a
// crash means records are read again, never skipped (at least once).
func NewConsumer(brokers []string, group, topic string) (*kgo.Client, error) {
	return kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.DisableAutoCommit(),
		// A new group starts at the oldest record Kafka still has.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.AllowAutoTopicCreation(),
	)
}

// Handler handles one batch of records. Returning an error means "try
// this batch again": Consume retries it with backoff and commits nothing.
// A record that can never be handled, such as one that does not decode,
// should be logged and skipped, not returned as an error, or it would
// block everything behind it.
type Handler func(ctx context.Context, records []*kgo.Record) error

// Consume polls client until ctx is cancelled, passing each batch of at
// most maxBatch records to handle and committing it once handled.
func Consume(ctx context.Context, client *kgo.Client, maxBatch int, log *slog.Logger, handle Handler) {
	for {
		fetches := client.PollRecords(ctx, maxBatch)
		if ctx.Err() != nil {
			return
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			if !errors.Is(err, context.Canceled) {
				log.Warn("kafka fetch failed", "topic", topic, "partition", partition, "err", err)
			}
		})
		records := fetches.Records()
		if len(records) == 0 {
			continue
		}

		backoff := 100 * time.Millisecond
		for {
			err := handle(ctx, records)
			if err == nil {
				break
			}
			if ctx.Err() != nil {
				return // shutting down; the batch is read again next start
			}
			log.Error("handling batch failed; retrying", "records", len(records), "retry_in", backoff, "err", err)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return
			}
			backoff = min(backoff*2, 30*time.Second)
		}

		if err := client.CommitRecords(ctx, records...); err != nil && ctx.Err() == nil {
			// Not fatal: the batch is handled again after a restart, and
			// handlers are written to cope with that.
			log.Warn("kafka commit failed", "err", err)
		}
	}
}
