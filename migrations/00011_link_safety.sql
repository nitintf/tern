-- Why a link was disabled, and which links still need checking against
-- Google Safe Browsing.

-- +goose Up

-- owner: its owner turned it off. Any other value: Tern blocked it
-- because Safe Browsing lists the destination as unsafe.
ALTER TABLE links ADD COLUMN disabled_reason text
    CHECK (disabled_reason IN ('owner', 'malware', 'phishing', 'unwanted_software'));
UPDATE links SET disabled_reason = 'owner' WHERE disabled_at IS NOT NULL;
-- No CHECK that a disabled link has a reason: API instances still running
-- the previous release disable links without one during a deploy. Code
-- reads a missing reason as 'owner'.

-- The links the worker rescans: one row per active link, added with the
-- link and removed when it is disabled or expires. A separate table, so
-- the daily checked_at update does not rewrite rows of links, the table
-- every redirect reads.
CREATE TABLE link_checks (
    link_id    bigint      PRIMARY KEY REFERENCES links (id) ON DELETE CASCADE,
    -- When Safe Browsing last said the URL was safe. NULL: not checked
    -- by the worker yet, so it goes first.
    checked_at timestamptz
);
-- The rescan reads the least recently checked links first.
CREATE INDEX link_checks_checked_idx ON link_checks (checked_at NULLS FIRST, link_id);

INSERT INTO link_checks (link_id)
SELECT id FROM links
WHERE disabled_at IS NULL AND (expires_at IS NULL OR expires_at > now());

-- +goose Down
DROP TABLE link_checks;
ALTER TABLE links DROP COLUMN disabled_reason;
