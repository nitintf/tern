package idempotency

import (
	"context"
	"time"
)

// Purger deletes expired keys. *postgres.Store implements it.
type Purger interface {
	DeleteIdempotencyKeysBefore(ctx context.Context, cutoff time.Time, batchSize int32) (int64, error)
}

// Purge deletes every key older than TTL, 1,000 at a time, and returns
// how many it deleted. The worker runs it on a schedule.
func Purge(ctx context.Context, p Purger, now time.Time) (int64, error) {
	const batch = 1000
	var total int64
	for {
		n, err := p.DeleteIdempotencyKeysBefore(ctx, now.Add(-TTL), batch)
		if err != nil {
			return total, err
		}
		total += n
		if n < batch {
			return total, nil
		}
	}
}
