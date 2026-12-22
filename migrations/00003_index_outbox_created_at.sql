-- The cleanup job deletes outbox rows older than a day, oldest first.
-- This index lets it find them without scanning the whole table.
--
-- On a large production table, build it with CREATE INDEX CONCURRENTLY,
-- outside a transaction (goose's NO TRANSACTION annotation), so writes
-- are not blocked meanwhile.

-- +goose Up
CREATE INDEX outbox_created_at_idx ON outbox (created_at);

-- +goose Down
DROP INDEX outbox_created_at_idx;
