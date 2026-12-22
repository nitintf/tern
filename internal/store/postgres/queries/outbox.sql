-- name: InsertOutboxEvent :exec
-- Debezium publishes each row to the topic tern.<aggregatetype>,
-- keyed by aggregateid. See migrations/00002_create_outbox.sql.
INSERT INTO outbox (aggregatetype, aggregateid, type, payload)
VALUES (@aggregate_type, @aggregate_id, @type, @payload);
