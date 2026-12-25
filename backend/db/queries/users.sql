-- name: UpsertUserByHandle :one
INSERT INTO app_user (id, handle)
VALUES ($1, $2)
ON CONFLICT (handle) DO UPDATE SET handle = EXCLUDED.handle
RETURNING *;

-- name: GetUser :one
SELECT * FROM app_user WHERE id = $1;

-- name: SetUserSettings :one
UPDATE app_user SET settings = $2 WHERE id = $1 RETURNING *;

-- name: AnonymizeUser :exec
UPDATE app_user
SET handle = 'deleted-' || substr(id::text, 1, 8),
    oidc_subject = NULL,
    settings = '{}'::jsonb,
    deleted_at = now()
WHERE id = $1;

-- name: ListHandles :many
SELECT id, handle FROM app_user WHERE id = ANY(sqlc.arg('ids')::uuid[]);
