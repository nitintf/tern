-- Idempotency keys for POST /links. A client sends the same
-- Idempotency-Key header on every retry of one request; the first request
-- does the work and its response is stored here, and retries get that
-- stored response instead of creating a second link.

-- +goose Up
CREATE TABLE idempotency_keys (
    key           text        NOT NULL,
    -- SHA-256 of method, path and body: the same key with a different
    -- request is a client bug, and is refused.
    request_hash  bytea       NOT NULL,
    -- NULL while the first request is still running.
    status_code   integer,
    content_type  text,
    location      text,
    response_body bytea,
    created_at    timestamptz NOT NULL,

    CONSTRAINT idempotency_keys_pkey PRIMARY KEY (key),
    CONSTRAINT idempotency_keys_key_length CHECK (length(key) BETWEEN 1 AND 255)
);

-- The worker deletes expired keys, oldest first.
CREATE INDEX idempotency_keys_created_at_idx ON idempotency_keys (created_at);

-- +goose Down
DROP TABLE idempotency_keys;
