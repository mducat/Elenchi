-- name: CreateConflict :one
INSERT INTO conflict (id, debate_id, kind, source_inference_id, source_statement_id,
                      target_statement_id, target_inference_id, rationale, critical_question_id, created_by, contribution_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: GetConflict :one
SELECT * FROM conflict WHERE id = $1;

-- name: LockConflict :one
SELECT * FROM conflict WHERE id = $1 FOR UPDATE;

-- name: SettleConflict :one
-- Where an objection stands, once put back or reviewed: the last decision on it, unless its author answered it.
UPDATE conflict k SET withdrawn_at = NULL, review_status = COALESCE(r.decision, 'PROPOSED'::review_status), reviewed_by = r.reviewer_id, reviewed_at = r.created_at
FROM (SELECT sqlc.arg('id')::uuid AS id) x
LEFT JOIN LATERAL (SELECT * FROM review WHERE conflict_id = x.id ORDER BY created_at DESC LIMIT 1) r ON r.reply IS NULL
WHERE k.id = x.id
RETURNING k.*;

-- name: WithdrawConflict :exec
UPDATE conflict SET review_status = 'RETRACTED', reviewed_by = NULL, reviewed_at = NULL, withdrawn_at = now() WHERE id = $1;

-- name: ListDebateConflicts :many
SELECT * FROM conflict WHERE debate_id = $1 ORDER BY created_at, id LIMIT $2;
