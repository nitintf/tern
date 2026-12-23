-- Sign-in by email link or code instead of a password.

-- +goose Up

-- Passwords are gone: an account signs in with a link or code sent to
-- its email, or with a connected Google or GitHub login.
ALTER TABLE users DROP COLUMN password_hash;

-- One row per sign-in email sent. The link's token and the code are
-- secrets, so only their SHA-256 hashes are stored: a leaked table cannot
-- be used to sign in.
CREATE TABLE login_tokens (
    id         bigint      GENERATED ALWAYS AS IDENTITY,
    email      text        NOT NULL,
    token_hash bytea       NOT NULL,
    -- Hashed with the token hash as salt, so equal codes differ here.
    code_hash  bytea       NOT NULL,
    -- Wrong codes entered; the code stops working after a few.
    attempts   integer     NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    -- Also set to now() when a newer email for the same address replaces it.
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,

    CONSTRAINT login_tokens_pkey PRIMARY KEY (id),
    CONSTRAINT login_tokens_token_hash_key UNIQUE (token_hash),
    CONSTRAINT login_tokens_email_lowercase CHECK (email = lower(email))
);
-- Finds an address's latest email, and counts recent ones for the rate limit.
CREATE INDEX login_tokens_email_idx ON login_tokens (email, created_at DESC);
CREATE INDEX login_tokens_expires_at_idx ON login_tokens (expires_at);

-- +goose Down
DROP TABLE login_tokens;
ALTER TABLE users ADD COLUMN password_hash text;
