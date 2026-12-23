-- The signed-in devices of each account, for the "Sessions" list in the
-- dashboard, and one sign-in per provider per account.

-- +goose Up

-- One row per signed-in session. scs keeps the session data in sessions,
-- keyed by the secret cookie token; this table holds what the user sees
-- about it, keyed by a separate random ID that is safe to show. Deleting
-- a row signs that session out: the middleware checks for it on every
-- request.
CREATE TABLE user_sessions (
    id           text        NOT NULL,
    user_id      bigint      NOT NULL,
    user_agent   text        NOT NULL DEFAULT '',
    ip           text        NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    -- Updated at most once a minute, so most requests don't write.
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    -- The session's absolute lifetime ends here; the worker deletes the
    -- row after that.
    expires_at   timestamptz NOT NULL,

    CONSTRAINT user_sessions_pkey PRIMARY KEY (id),
    CONSTRAINT user_sessions_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT user_sessions_user_agent_length CHECK (length(user_agent) <= 512)
);
CREATE INDEX user_sessions_user_id_idx ON user_sessions (user_id, last_seen_at DESC);
CREATE INDEX user_sessions_expires_at_idx ON user_sessions (expires_at);

-- An account links at most one login per provider, so "Connected to
-- GitHub" always means one GitHub account.
ALTER TABLE user_identities
    ADD CONSTRAINT user_identities_user_provider_key UNIQUE (user_id, provider);
DROP INDEX user_identities_user_id_idx; -- the new constraint's index covers it

-- +goose Down
CREATE INDEX user_identities_user_id_idx ON user_identities (user_id);
ALTER TABLE user_identities DROP CONSTRAINT user_identities_user_provider_key;
DROP TABLE user_sessions;
