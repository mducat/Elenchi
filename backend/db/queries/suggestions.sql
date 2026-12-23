-- name: CreateSuggestion :one
INSERT INTO suggestion (id, contribution_id, job_id, kind, ref, payload, confidence, provenance)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (job_id, kind, ref) DO UPDATE SET payload = suggestion.payload
RETURNING *;

-- name: ListSuggestionsByContribution :many
SELECT * FROM suggestion WHERE contribution_id = $1 ORDER BY kind, length(ref), ref; -- s2 before s10

-- name: GetSuggestion :one
SELECT * FROM suggestion WHERE id = $1;

-- name: GetSuggestionByRef :one
SELECT * FROM suggestion WHERE job_id = $1 AND kind = $2 AND ref = $3;

-- name: ReviewSuggestion :one
UPDATE suggestion
SET status = $2, result_id = $3, reviewed_by = $4, reviewed_at = now(), review_note = $5
WHERE id = $1 AND status IN ('PENDING','DEFERRED')
RETURNING *;
