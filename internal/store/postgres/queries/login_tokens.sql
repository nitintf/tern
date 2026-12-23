-- name: CreateLoginToken :one
-- Records a sign-in email, and ends any earlier one for the same address
-- that is still unused, so only the newest link and code work.
WITH superseded AS (
    UPDATE login_tokens
    SET expires_at = now()
    WHERE email = @email AND used_at IS NULL AND expires_at > now()
)
INSERT INTO login_tokens (email, token_hash, code_hash, expires_at)
VALUES (@email, @token_hash, @code_hash, @expires_at)
RETURNING id;

-- name: CountLoginTokensSince :one
SELECT count(*) FROM login_tokens
WHERE email = @email AND created_at > @since;

-- name: ConsumeLoginTokenByHash :one
-- Uses a link: works once, before it expires.
UPDATE login_tokens
SET used_at = now()
WHERE token_hash = @token_hash AND used_at IS NULL AND expires_at > now()
RETURNING email;

-- name: GetActiveLoginToken :one
-- The address's newest working sign-in email, for checking a code.
SELECT id, email, token_hash, code_hash, attempts, created_at, expires_at, used_at
FROM login_tokens
WHERE email = @email AND used_at IS NULL AND expires_at > now()
ORDER BY created_at DESC
LIMIT 1;

-- name: ConsumeLoginTokenByID :one
UPDATE login_tokens
SET used_at = now()
WHERE id = @id AND used_at IS NULL AND expires_at > now()
RETURNING email;

-- name: AddLoginTokenAttempt :one
UPDATE login_tokens
SET attempts = attempts + 1
WHERE id = @id
RETURNING attempts;

-- name: DeleteExpiredLoginTokens :execrows
-- Rows stay a day past expiry, so the hourly rate limit still sees them.
DELETE FROM login_tokens
WHERE expires_at <= @before;
