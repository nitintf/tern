// Package outbox keeps the outbox table small.
//
// Debezium publishes events by reading the write-ahead log, not the
// table, so a row is useless once it is committed. Nothing deletes rows
// on its own, though, and the table would grow forever. The Cleaner
// deletes rows past a retention period. Keeping them for a while makes
// recent events easy to inspect when debugging.
package outbox

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/nitintf/tern/internal/store"
)

// Store is what the Cleaner needs. *postgres.Store implements it.
type Store interface {
	DeleteOutboxBefore(ctx context.Context, cutoff time.Time, batchSize int32) (int64, error)
	ReplicationSlotStatus(ctx context.Context, slot string) (store.SlotStatus, error)
}

// Cleaner deletes old outbox rows; the worker calls RunOnce on a
// schedule. After each run it logs
// whether Debezium is publishing: a warning means events are piling up
// unpublished and someone should look.
type Cleaner struct {
	Store     Store
	Log       *slog.Logger
	Retention time.Duration // rows older than this are deleted
	Slot      string        // Debezium's replication slot
	BatchSize int32         // rows per DELETE; 0 means 1,000

	// Now returns the current time. Tests set it; nil means time.Now.
	Now func() time.Time
}

// RunOnce deletes every row past retention, in batches, then logs the
// result and Debezium's lag.
func (c *Cleaner) RunOnce(ctx context.Context) error {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	batch := c.BatchSize
	if batch <= 0 {
		batch = 1000
	}
	cutoff := now().Add(-c.Retention)

	var deleted int64
	for {
		n, err := c.Store.DeleteOutboxBefore(ctx, cutoff, batch)
		if err != nil {
			return err
		}
		deleted += n
		if n < int64(batch) {
			break // fewer than a full batch: nothing older is left
		}
	}

	status, err := c.Store.ReplicationSlotStatus(ctx, c.Slot)
	switch {
	case errors.Is(err, store.ErrNotFound):
		c.Log.WarnContext(ctx, "outbox cleaned; Debezium slot missing, events are not being published",
			"deleted", deleted, "slot", c.Slot)
	case err != nil:
		return err
	case !status.Active:
		c.Log.WarnContext(ctx, "outbox cleaned; Debezium is not connected, events are not being published",
			"deleted", deleted, "slot", c.Slot, "debezium_lag_bytes", status.LagBytes)
	default:
		c.Log.InfoContext(ctx, "outbox cleaned", "deleted", deleted, "debezium_lag_bytes", status.LagBytes)
	}
	return nil
}
