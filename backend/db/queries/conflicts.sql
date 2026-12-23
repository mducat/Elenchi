-- name: CreateConflict :one
INSERT INTO conflict (id, debate_id, kind, source_inference_id, source_statement_id,
                      target_statement_id, target_inference_id, rationale, critical_question_id, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetConflict :one
SELECT * FROM conflict WHERE id = $1;

-- name: ReviewConflict :one
UPDATE conflict SET review_status = $2, reviewed_by = $3, reviewed_at = now()
WHERE id = $1 AND review_status = 'PROPOSED'
RETURNING *;

-- name: ListDebateConflicts :many
SELECT * FROM conflict WHERE debate_id = $1 ORDER BY created_at LIMIT $2;
