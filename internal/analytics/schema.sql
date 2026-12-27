-- The clicks table. The worker runs this at startup; every statement is
-- safe to run again.
--
-- MergeTree keeps rows sorted by the ORDER BY key on disk, so the
-- dashboard's queries, which always filter by owner and usually by link,
-- read only the parts of the table they need. Partitions are months, so
-- old data is dropped a whole month at a time by the TTL.
CREATE TABLE IF NOT EXISTS clicks (
    id            UUID,
    occurred_at   DateTime64(3, 'UTC'),
    code          String,
    link_id       UInt64,
    owner_id      Int64,
    referrer_host LowCardinality(String),
    country       LowCardinality(String),
    device        LowCardinality(String),
    browser       LowCardinality(String),
    os            LowCardinality(String),
    is_bot        Bool,
    visitor       FixedString(16)
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (owner_id, link_id, occurred_at)
TTL toDateTime(occurred_at) + INTERVAL 2 YEAR;

-- Added after the table was first created. ADD COLUMN only changes
-- metadata: old parts read the default until they are merged.
ALTER TABLE clicks ADD COLUMN IF NOT EXISTS trigger LowCardinality(String) DEFAULT 'link';
ALTER TABLE clicks ADD COLUMN IF NOT EXISTS destination String DEFAULT '';
ALTER TABLE clicks ADD COLUMN IF NOT EXISTS city String DEFAULT '';
ALTER TABLE clicks ADD COLUMN IF NOT EXISTS region String DEFAULT ''
