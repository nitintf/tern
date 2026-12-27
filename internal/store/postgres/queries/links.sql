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
    INSERT INTO links (id, code, custom, url, created_at, expires_at, owner_id, ios_url, android_url, geo)
    VALUES (@id, @code, @custom, @url, @created_at, sqlc.narg(expires_at), sqlc.narg(owner_id),
            sqlc.narg(ios_url), sqlc.narg(android_url), sqlc.narg(geo))
    RETURNING id, code, custom, url, created_at, expires_at, disabled_at, owner_id, disabled_reason, ios_url, android_url, geo
), event AS (
    INSERT INTO outbox (aggregatetype, aggregateid, type, payload)
    SELECT @aggregate_type::text, created.code, @event_type::text, @payload::bytea
    FROM created
), watched AS (
    -- The worker checks the URL again soon, then once a day.
    INSERT INTO link_checks (link_id)
    SELECT created.id FROM created
)
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id, disabled_reason, ios_url, android_url, geo FROM created;

-- name: GetLinkByCode :one
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id, disabled_reason, ios_url, android_url, geo
FROM links
WHERE code = @code;

-- name: DisableLink :one
-- Disables a link and saves its link.disabled event. Only a link that is
-- not disabled yet changes, so the first time is kept and the event is
-- written once. No row back means nothing changed, and no event either.
-- A disabled link is no longer rescanned.
WITH disabled AS (
    UPDATE links
    SET disabled_at = @disabled_at::timestamptz, disabled_reason = @disabled_reason::text
    WHERE code = @code AND disabled_at IS NULL
    RETURNING id, code, custom, url, created_at, expires_at, disabled_at, owner_id, disabled_reason, ios_url, android_url, geo
), event AS (
    INSERT INTO outbox (aggregatetype, aggregateid, type, payload)
    SELECT @aggregate_type::text, disabled.code, @event_type::text, @payload::bytea
    FROM disabled
), unwatched AS (
    DELETE FROM link_checks USING disabled WHERE link_checks.link_id = disabled.id
)
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id, disabled_reason, ios_url, android_url, geo FROM disabled;

-- name: ListLinksByOwner :many
-- The first page of a user's links, newest first.
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id, disabled_reason, ios_url, android_url, geo
FROM links
WHERE owner_id = @owner_id
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: ListLinksByOwnerBefore :many
-- The page after a cursor: links older than the last one seen. Two
-- queries instead of one with an optional cursor, so each has one plan
-- that uses links_owner_created_idx.
SELECT id, code, custom, url, created_at, expires_at, disabled_at, owner_id, disabled_reason, ios_url, android_url, geo
FROM links
WHERE owner_id = @owner_id
  AND (created_at, id) < (@before_created_at::timestamptz, @before_id::bigint)
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: LinksToCheck :many
-- The links whose URLs are due for a Safe Browsing check: never checked
-- by the worker first, then the least recently checked. Disabled links
-- have no link_checks row. Expired ones still do, until the caller
-- forgets them.
SELECT l.id, l.code, l.url, l.expires_at, l.ios_url, l.android_url, l.geo
FROM link_checks c
JOIN links l ON l.id = c.link_id
WHERE c.checked_at IS NULL OR c.checked_at < @checked_before::timestamptz
ORDER BY c.checked_at NULLS FIRST, c.link_id
LIMIT @row_limit;

-- name: MarkLinksChecked :exec
UPDATE link_checks SET checked_at = @checked_at::timestamptz
WHERE link_id = ANY(@ids::bigint[]);

-- name: ForgetLinkChecks :exec
-- Stops rescanning links, for those that expired.
DELETE FROM link_checks WHERE link_id = ANY(@ids::bigint[]);
