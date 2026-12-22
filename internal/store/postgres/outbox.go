package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nitintf/tern/internal/store"
	"github.com/nitintf/tern/internal/store/postgres/db"
)

// DeleteOutboxBefore deletes up to batchSize outbox rows created before
// cutoff, oldest first, and returns how many it deleted.
func (s *Store) DeleteOutboxBefore(ctx context.Context, cutoff time.Time, batchSize int32) (int64, error) {
	n, err := db.New(s.primary).DeleteOutboxBefore(ctx, db.DeleteOutboxBeforeParams{
		Before:    cutoff,
		BatchSize: batchSize,
	})
	if err != nil {
		return 0, fmt.Errorf("postgres: delete outbox rows: %w", err)
	}
	return n, nil
}

// ReplicationSlotStatus reports whether the replication slot's reader
// (Debezium) is connected, and how many bytes of committed changes it has
// not confirmed yet. store.ErrNotFound means the slot does not exist:
// Debezium was never registered, or its slot was dropped.
func (s *Store) ReplicationSlotStatus(ctx context.Context, slot string) (store.SlotStatus, error) {
	row, err := db.New(s.primary).ReplicationSlotStatus(ctx, slot)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return store.SlotStatus{}, store.ErrNotFound
		}
		return store.SlotStatus{}, fmt.Errorf("postgres: replication slot status: %w", err)
	}
	return store.SlotStatus{Active: row.Active, LagBytes: row.LagBytes}, nil
}
