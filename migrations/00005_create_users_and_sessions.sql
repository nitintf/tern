-- Accounts, logins through OAuth providers, and server-side sessions.

-- +goose Up

-- One row per account. Emails are stored lowercased by the app, so the
-- unique constraint also blocks case variants.
CREATE TABLE users (
    id              bigint      GENERATED ALWAYS AS IDENTITY,
    email           text        NOT NULL,
    -- Argon2id hash in PHC format. NULL for accounts that only log in
    -- through an OAuth provider.
    password_hash   text,
    -- Stored in every session. "Log out everywhere" and password changes
    -- bump it, which invalidates every existing session at once.
    session_version integer     NOT NULL DEFAULT 1,
    created_at      timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT users_pkey PRIMARY KEY (id),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_email_length CHECK (length(email) BETWEEN 3 AND 254),
    CONSTRAINT users_email_lowercase CHECK (email = lower(email))
);

-- Links an account to a login at an OAuth provider ("github", user 1234).
CREATE TABLE user_identities (
    provider         text        NOT NULL,
    provider_user_id text        NOT NULL,
    user_id          bigint      NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT user_identities_pkey PRIMARY KEY (provider, provider_user_id),
    CONSTRAINT user_identities_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX user_identities_user_id_idx ON user_identities (user_id);

-- Sessions, in the layout github.com/alexedwards/scs/pgxstore expects.
-- data is scs's encoded session; expired rows are deleted by the store.
CREATE TABLE sessions (
    token  text        NOT NULL,
    data   bytea       NOT NULL,
    expiry timestamptz NOT NULL,

    CONSTRAINT sessions_pkey PRIMARY KEY (token)
);
CREATE INDEX sessions_expiry_idx ON sessions (expiry);

-- +goose Down
DROP TABLE sessions;
DROP TABLE user_identities;
DROP TABLE users;
