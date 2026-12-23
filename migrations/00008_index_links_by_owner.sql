-- The dashboard lists a user's links newest first, a page at a time.
-- This index answers that without sorting: Postgres walks it from the
-- newest entry and stops after one page.

-- +goose Up
CREATE INDEX links_owner_created_idx ON links (owner_id, created_at DESC, id DESC);
DROP INDEX links_owner_id_idx; -- the new index covers owner_id lookups too

-- +goose Down
CREATE INDEX links_owner_id_idx ON links (owner_id);
DROP INDEX links_owner_created_idx;
