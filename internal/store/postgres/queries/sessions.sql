-- name: CreateSession :exec
INSERT INTO user_sessions (id, user_id, user_agent, ip, expires_at)
VALUES (@id, @user_id, @user_agent, @ip, @expires_at);

-- name: GetSessionUser :one
-- The user behind a live session, for every signed-in request. It also
-- marks the session as seen, at most once a minute.
WITH touched AS (
    UPDATE user_sessions
    SET last_seen_at = now()
    WHERE id = @id AND user_id = @user_id
      AND last_seen_at < now() - interval '1 minute'
)
SELECT u.id, u.email, u.session_version, u.created_at
FROM user_sessions AS s
JOIN users AS u ON u.id = s.user_id
WHERE s.id = @id AND s.user_id = @user_id AND s.expires_at > now();

-- name: ListSessions :many
-- The user's live sessions, most recently used first. Sessions idle since
-- before idle_cutoff have timed out and are left out.
SELECT id, user_id, user_agent, ip, created_at, last_seen_at, expires_at
FROM user_sessions
WHERE user_id = @user_id AND expires_at > now() AND last_seen_at > @idle_cutoff
ORDER BY last_seen_at DESC, id;

-- name: DeleteSession :execrows
DELETE FROM user_sessions
WHERE id = @id AND user_id = @user_id;

-- name: DeleteUserSessions :exec
DELETE FROM user_sessions
WHERE user_id = @user_id;

-- name: DeleteExpiredSessions :execrows
DELETE FROM user_sessions
WHERE expires_at <= @now;
