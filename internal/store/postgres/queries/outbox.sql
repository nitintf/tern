-- name: DeleteOutboxBefore :execrows
-- Deletes up to batch_size outbox rows created before the cutoff, oldest
-- first. Small batches keep each delete short, so it never holds locks
-- long. Debezium reads events from the write-ahead log, not from this
-- table, so deleting a row never loses its event.
DELETE FROM outbox
WHERE id IN (
    SELECT old.id FROM outbox AS old
    WHERE old.created_at < @before
    ORDER BY old.created_at
    LIMIT @batch_size
);

-- name: ReplicationSlotStatus :one
-- Whether the slot's reader (Debezium) is connected, and how many bytes
-- of write-ahead log it has not confirmed yet. Connected with a small,
-- steady lag is healthy. Disconnected, or a lag that keeps growing,
-- means events are not being published.
SELECT active::boolean AS active, pg_wal_lsn_diff(pg_current_wal_lsn(), confirmed_flush_lsn)::bigint AS lag_bytes
FROM pg_catalog.pg_replication_slots
WHERE slot_name = @slot_name::text;
