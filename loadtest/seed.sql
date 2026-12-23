-- Inserts :n links for load tests, with codes lt-0, lt-1, ... and no
-- owner, so they never show in anyone's dashboard. Run with:
--   make loadtest-seed N=10000
--
-- IDs come from link_code_seq like any link's: each nextval reserves a
-- block of 1,000 numbers (its step), so one call per 1,000 links keeps
-- these IDs clear of the ones the API hands out. No outbox rows: nothing
-- downstream needs to hear about test links.
\set ON_ERROR_STOP on

DELETE FROM links WHERE code LIKE 'lt-%' AND owner_id IS NULL;

WITH blocks AS (
    SELECT b, nextval('link_code_seq') AS start
    FROM generate_series(0, (:n - 1) / 1000) AS b
)
INSERT INTO links (id, code, custom, url)
SELECT blocks.start + g % 1000, 'lt-' || g, true, 'https://example.com/loadtest/' || g
FROM generate_series(0, :n - 1) AS g
JOIN blocks ON blocks.b = g / 1000;

SELECT count(*) AS load_test_links FROM links WHERE code LIKE 'lt-%' AND owner_id IS NULL;
