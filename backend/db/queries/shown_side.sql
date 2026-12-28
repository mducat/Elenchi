-- name: ListShownSides :many
-- The sides that some people showed in a debate, oldest first. `current_id` is their answer as it is now, or nothing once it
-- is no longer one that can be read there.
SELECT s.user_id, s.stance, s.since, v.text, h.id AS current_id, h.text AS current_text
FROM shown_side s
LEFT JOIN statement v ON v.id = s.answer_id
LEFT JOIN statement h ON h.canonical_id = v.canonical_id
  AND h.status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
  AND EXISTS (SELECT 1 FROM debate_answer a WHERE a.debate_id = s.debate_id AND a.statement_id = h.canonical_id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden m WHERE m.target_type = 'statement' AND m.target_id IN (h.id, v.id))
WHERE s.debate_id = sqlc.arg('debate_id') AND s.user_id = ANY(sqlc.arg('users')::uuid[])
ORDER BY s.id;

-- name: AddShownSide :exec
INSERT INTO shown_side (debate_id, user_id, stance, answer_id) VALUES ($1, $2, $3, $4);

-- name: DeleteShownSide :exec
DELETE FROM shown_side WHERE debate_id = $1 AND user_id = $2;

-- name: DeleteShownSidesByUser :exec
DELETE FROM shown_side WHERE user_id = $1;

-- name: ListShownSidesByUser :many
SELECT s.debate_id, s.stance, s.since, v.text FROM shown_side s LEFT JOIN statement v ON v.id = s.answer_id
WHERE s.user_id = $1 ORDER BY s.id;
