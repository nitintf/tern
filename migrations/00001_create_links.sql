-- Links and the sequence their numbers come from.
-- See docs/short-codes.md for how numbers become codes.

-- +goose Up

-- Each nextval() returns the start of a block of 1,000 numbers that one API
-- instance hands out from memory: 1, 1001, 2001, ...
-- MAXVALUE keeps the last block inside the 2^40 numbers internal/shortcode
-- can encode (2^40 - 1000), so the sequence errors before codes run out.
CREATE SEQUENCE link_code_seq
    AS bigint
    START WITH 1
    INCREMENT BY 1000
    MINVALUE 1
    MAXVALUE 1099511626776
    NO CYCLE;

CREATE TABLE links (
    -- The number from link_code_seq. Generated codes are made from it;
    -- custom aliases still take one, as the primary key.
    id          bigint      NOT NULL,

    -- COLLATE "C" compares bytes, so codes stay case-sensitive
    -- ("Abc" and "abc" are different links) and the index is faster.
    code        text        COLLATE "C" NOT NULL,
    custom      boolean     NOT NULL DEFAULT false,
    url         text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz,
    disabled_at timestamptz,

    -- Named constraints, so the store can tell which one a violation hit.
    CONSTRAINT links_pkey PRIMARY KEY (id),
    CONSTRAINT links_code_key UNIQUE (code),
    CONSTRAINT links_id_range CHECK (id > 0 AND id < 1099511627776),
    CONSTRAINT links_code_length CHECK (char_length(code) BETWEEN 3 AND 50),
    CONSTRAINT links_url_length CHECK (char_length(url) BETWEEN 1 AND 2048),
    CONSTRAINT links_expiry_after_creation CHECK (expires_at IS NULL OR expires_at > created_at)
);

COMMENT ON TABLE links IS 'One row per short link. Rules live in internal/link; these constraints are the last line of defence.';

-- +goose Down
DROP TABLE links;
DROP SEQUENCE link_code_seq;
