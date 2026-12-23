-- name: CreateUser :one
INSERT INTO users (email, password_hash)
VALUES (@email, @password_hash)
RETURNING id, email, password_hash, session_version, created_at;

-- name: CreateUserWithIdentity :one
-- Creates an account and its first OAuth login in one statement.
WITH created AS (
    INSERT INTO users (email)
    VALUES (@email)
    RETURNING id, email, password_hash, session_version, created_at
), identity AS (
    INSERT INTO user_identities (provider, provider_user_id, user_id)
    SELECT @provider::text, @provider_user_id::text, created.id FROM created
)
SELECT id, email, password_hash, session_version, created_at FROM created;

-- name: GetUserByID :one
SELECT id, email, password_hash, session_version, created_at
FROM users
WHERE id = @id;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, session_version, created_at
FROM users
WHERE email = @email;

-- name: GetUserByIdentity :one
SELECT u.id, u.email, u.password_hash, u.session_version, u.created_at
FROM user_identities AS i
JOIN users AS u ON u.id = i.user_id
WHERE i.provider = @provider AND i.provider_user_id = @provider_user_id;

-- name: BumpSessionVersion :one
-- Invalidates every session of the user: sessions carry the old version.
UPDATE users
SET session_version = session_version + 1
WHERE id = @id
RETURNING session_version;
