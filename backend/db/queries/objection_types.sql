-- name: SayObjectionType :exec
INSERT INTO objection_type (id, conflict_id, said_by, type, reason, side, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListObjectionTypes :many
-- What was said of the objections of a debate, oldest first.
SELECT sqlc.embed(t), u.handle FROM objection_type t JOIN conflict c ON c.id = t.conflict_id LEFT JOIN app_user u ON u.id = t.created_by
WHERE c.debate_id = $1
ORDER BY t.created_at, t.id;
