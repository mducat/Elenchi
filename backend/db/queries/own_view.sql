-- name: GetOwnView :one
SELECT choices FROM own_view WHERE user_id = $1 AND debate_id = $2;

-- name: SetOwnView :exec
INSERT INTO own_view (user_id, debate_id, choices) VALUES ($1, $2, $3)
ON CONFLICT (user_id, debate_id) DO UPDATE SET choices = EXCLUDED.choices, updated_at = now();

-- name: DeleteOwnView :exec
DELETE FROM own_view WHERE user_id = $1 AND debate_id = $2;

-- name: DeleteOwnViewsByUser :exec
DELETE FROM own_view WHERE user_id = $1;

-- name: ListOwnViews :many
SELECT debate_id, choices FROM own_view WHERE user_id = $1 ORDER BY debate_id;

-- name: ListClaimWords :many
SELECT id, canonical_id::uuid AS canonical_id, text FROM statement WHERE id = ANY(sqlc.arg('ids')::uuid[]);
