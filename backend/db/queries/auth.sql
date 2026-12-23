-- name: CreateSession :exec
INSERT INTO user_session (id_hash, user_id, expires_at) VALUES ($1, $2, $3);

-- name: GetSessionUser :one
SELECT sqlc.embed(app_user), s.expires_at, s.last_seen_at
FROM user_session s JOIN app_user ON app_user.id = s.user_id
WHERE s.id_hash = $1 AND s.expires_at > now();

-- name: TouchSession :exec
UPDATE user_session SET last_seen_at = now(), expires_at = $2 WHERE id_hash = $1;

-- name: DeleteSession :exec
DELETE FROM user_session WHERE id_hash = $1;

-- name: DeleteUserSessions :exec
DELETE FROM user_session WHERE user_id = $1;

-- name: DeleteExpiredSessions :execrows
DELETE FROM user_session WHERE expires_at <= now();

-- name: GetUserByOIDCSubject :one
SELECT * FROM app_user WHERE oidc_subject = $1;

-- name: CreateOIDCUser :one
INSERT INTO app_user (id, handle, oidc_subject) VALUES ($1, $2, $3)
RETURNING *;

-- name: HandleTaken :one
SELECT EXISTS (SELECT 1 FROM app_user WHERE handle = $1);
