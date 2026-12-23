-- name: InsertSnapshot :one
INSERT INTO snapshot (id, debate_id, content_hash, content)
VALUES ($1, $2, $3, $4)
ON CONFLICT (debate_id, content_hash) DO UPDATE SET content_hash = EXCLUDED.content_hash
RETURNING id, debate_id, content_hash, created_at;

-- name: GetSnapshot :one
SELECT * FROM snapshot WHERE id = $1;

-- name: CreateEvaluation :one
INSERT INTO evaluation (id, debate_id, semantics, value_profile_id, parameters, engine_version, requested_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: SetEvaluationJob :exec
UPDATE evaluation SET job_id = $2 WHERE id = $1;

-- name: GetEvaluation :one
SELECT * FROM evaluation WHERE id = $1;

-- name: CompleteEvaluation :exec
UPDATE evaluation SET status = $2, snapshot_id = $3, result = $4, completed_at = now()
WHERE id = $1;
