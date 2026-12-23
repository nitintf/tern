-- Every new link belongs to the user who created it. Only the owner can
-- read its details or disable it. Links made before accounts existed have
-- no owner.

-- +goose Up
ALTER TABLE links
    ADD COLUMN owner_id bigint,
    ADD CONSTRAINT links_owner_fkey FOREIGN KEY (owner_id) REFERENCES users (id) ON DELETE SET NULL;
CREATE INDEX links_owner_id_idx ON links (owner_id);

-- +goose Down
ALTER TABLE links DROP COLUMN owner_id;
