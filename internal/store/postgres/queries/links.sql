-- name: NextCodeBlock :one
-- Reserves the next block of 1,000 numbers; returns its first number.
SELECT nextval('link_code_seq')::bigint AS block_start;

-- name: InsertLink :one
INSERT INTO links (id, code, custom, url, created_at, expires_at)
VALUES (@id, @code, @custom, @url, @created_at, sqlc.narg(expires_at))
RETURNING id, code, custom, url, created_at, expires_at, disabled_at;

-- name: GetLinkByCode :one
SELECT id, code, custom, url, created_at, expires_at, disabled_at
FROM links
WHERE code = @code;

-- name: DisableLink :one
-- Only changes a link that is not disabled yet, so the first time is kept.
-- No row back means the link is missing or was already disabled.
UPDATE links
SET disabled_at = @disabled_at::timestamptz
WHERE code = @code AND disabled_at IS NULL
RETURNING id, code, custom, url, created_at, expires_at, disabled_at;
