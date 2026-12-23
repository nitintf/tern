-- Idempotency keys are now stored with the caller's scope in front
-- ("u42:<client key>"), so the column must fit a 255-character client key
-- plus the prefix.

-- +goose Up
ALTER TABLE idempotency_keys
    DROP CONSTRAINT idempotency_keys_key_length,
    ADD CONSTRAINT idempotency_keys_key_length CHECK (length(key) BETWEEN 1 AND 320);

-- +goose Down
ALTER TABLE idempotency_keys
    DROP CONSTRAINT idempotency_keys_key_length,
    ADD CONSTRAINT idempotency_keys_key_length CHECK (length(key) BETWEEN 1 AND 255);
