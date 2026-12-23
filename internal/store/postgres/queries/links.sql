-- Every write that publishes an event inserts its outbox row in the same
-- statement, through a CTE. One statement is atomic on its own, so the
-- link and its event are saved together or not at all, in a single round
-- trip and without BEGIN/COMMIT. Debezium publishes outbox rows to the
-- topic tern.<aggregatetype>, keyed by aggregateid.

-- name: NextCodeBlock :one
-- Reserves the next block of numbers; returns its first number.
SELECT nextval('link_code_seq')::bigint AS block_start;

-- name: CodeBlockSize :one
-- How many numbers each NextCodeBlock call reserves: the sequence's step.
SELECT seqincrement FROM pg_catalog.pg_sequence
WHERE seqrelid = 'link_code_seq'::regclass;

-- name: CreateLink :one
-- Saves a link and its link.created event. The payload is built by the
-- caller from the same values. If the insert fails, so does the event.
WITH created AS (
    INSERT INTO links (id, code, custom, url, created_at, expires_at, owner_id)
    VALUES (@id, @code, @custom, @url, @created_at, sqlc.narg(expires_at), sqlc.narg(owner_id))
    RETURNING id, code, custom, url, created_at, expires_at, disabled_at, owner_id
), event AS (
    INSERT INTO outbox (aggregatetype, aggregateid, type, payload)
    SELECT @aggregate_type::text, created.code, @event_type::text, @payload::bytea
    FROM created
)
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id FROM created;

-- name: GetLinkByCode :one
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id
FROM links
WHERE code = @code;

-- name: DisableLink :one
-- Disables a link and saves its link.disabled event. Only a link that is
-- not disabled yet changes, so the first time is kept and the event is
-- written once. No row back means nothing changed, and no event either.
WITH disabled AS (
    UPDATE links
    SET disabled_at = @disabled_at::timestamptz
    WHERE code = @code AND disabled_at IS NULL
    RETURNING id, code, custom, url, created_at, expires_at, disabled_at, owner_id
), event AS (
    INSERT INTO outbox (aggregatetype, aggregateid, type, payload)
    SELECT @aggregate_type::text, disabled.code, @event_type::text, @payload::bytea
    FROM disabled
)
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id FROM disabled;

-- name: ListLinksByOwner :many
-- The first page of a user's links, newest first.
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id
FROM links
WHERE owner_id = @owner_id
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: ListLinksByOwnerBefore :many
-- The page after a cursor: links older than the last one seen. Two
-- queries instead of one with an optional cursor, so each has one plan
-- that uses links_owner_created_idx.
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id
FROM links
WHERE owner_id = @owner_id
  AND (created_at, id) < (@before_created_at::timestamptz, @before_id::bigint)
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;
