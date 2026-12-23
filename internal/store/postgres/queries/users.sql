-- name: CreateUser :one
INSERT INTO users (email)
VALUES (@email)
RETURNING id, email, session_version, created_at;

-- name: CreateUserWithIdentity :one
-- Creates an account and its first OAuth login in one statement.
WITH created AS (
    INSERT INTO users (email)
    VALUES (@email)
    RETURNING id, email, session_version, created_at
), identity AS (
    INSERT INTO user_identities (provider, provider_user_id, user_id)
    SELECT @provider::text, @provider_user_id::text, created.id FROM created
)
SELECT id, email, session_version, created_at FROM created;

-- name: GetUserByID :one
SELECT id, email, session_version, created_at
FROM users
WHERE id = @id;

-- name: GetUserByEmail :one
SELECT id, email, session_version, created_at
FROM users
WHERE email = @email;

-- name: GetUserByIdentity :one
SELECT u.id, u.email, u.session_version, u.created_at
FROM user_identities AS i
JOIN users AS u ON u.id = i.user_id
WHERE i.provider = @provider AND i.provider_user_id = @provider_user_id;

-- name: BumpSessionVersion :one
-- Invalidates every session of the user: sessions carry the old version.
UPDATE users
SET session_version = session_version + 1
WHERE id = @id
RETURNING session_version;

-- name: ListIdentities :many
SELECT provider, provider_user_id, user_id, created_at
FROM user_identities
WHERE user_id = @user_id
ORDER BY provider;

-- name: CreateIdentity :exec
INSERT INTO user_identities (provider, provider_user_id, user_id)
VALUES (@provider, @provider_user_id, @user_id);

-- name: DeleteIdentity :execrows
DELETE FROM user_identities
WHERE user_id = @user_id AND provider = @provider;
