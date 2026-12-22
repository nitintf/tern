-- The transactional outbox. The API inserts a row here in the same
-- transaction as the change it describes; Debezium reads the insert from
-- the write-ahead log and publishes it to Kafka. No event is lost if a
-- process crashes between the write and the publish.

-- +goose Up

-- Column names are the ones Debezium's EventRouter expects:
--   aggregatetype picks the topic   ("link" -> tern.link)
--   aggregateid   is the message key ("ejQ3f0S"), so one link's events stay in order
--   type          is the event name  ("link.created", "link.disabled")
--   payload       is the message body: a protobuf events.v1.LinkEvent,
--                 defined in contracts/events/v1/link.proto
CREATE TABLE outbox (
    id            uuid        NOT NULL DEFAULT gen_random_uuid(),
    aggregatetype text        NOT NULL,
    aggregateid   text        NOT NULL,
    type          text        NOT NULL,
    payload       bytea       NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT outbox_pkey PRIMARY KEY (id)
);

-- Debezium streams only the tables in this publication. Creating it here,
-- instead of letting Debezium create one, means its database user needs
-- no superuser rights in production.
CREATE PUBLICATION dbz_publication FOR TABLE outbox;

-- +goose Down
DROP PUBLICATION dbz_publication;
DROP TABLE outbox;
