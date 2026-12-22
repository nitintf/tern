-- name: ClaimIdempotencyKey :execrows
-- Records that a request with this key has started. 0 rows means the key
-- exists already: a retry, or a concurrent duplicate.
INSERT INTO idempotency_keys (key, request_hash, created_at)
VALUES (@key, @request_hash, @created_at)
ON CONFLICT (key) DO NOTHING;

-- name: GetIdempotencyKey :one
SELECT key, request_hash, status_code, content_type, location, response_body, created_at
FROM idempotency_keys
WHERE key = @key;

-- name: SaveIdempotencyResponse :exec
UPDATE idempotency_keys
SET status_code   = @status_code,
    content_type  = @content_type,
    location      = @location,
    response_body = @response_body
WHERE key = @key;

-- name: DeleteIdempotencyKey :exec
-- Deletes the key only if it is still the row the caller saw, so two
-- requests replacing the same stale key cannot delete each other's.
DELETE FROM idempotency_keys
WHERE key = @key AND created_at = @created_at;

-- name: DeleteIdempotencyKeysBefore :execrows
DELETE FROM idempotency_keys
WHERE key IN (
    SELECT old.key FROM idempotency_keys AS old
    WHERE old.created_at < @before
    ORDER BY old.created_at
    LIMIT @batch_size
);
