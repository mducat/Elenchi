-- name: CreateSuggestion :one
INSERT INTO suggestion (id, contribution_id, job_id, kind, ref, payload, confidence, provenance)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (job_id, kind, ref) DO UPDATE SET payload = suggestion.payload
RETURNING *;

-- name: ListSuggestionsByContribution :many
SELECT * FROM suggestion WHERE contribution_id = $1 ORDER BY kind, length(ref), ref; -- s2 before s10

-- name: GetSuggestion :one
SELECT * FROM suggestion WHERE id = $1;

-- name: CountPendingClaims :many
-- Claims read in posts that their author has not decided on yet. The one a post answers, s0,
-- counts when the post says it too.
SELECT contribution_id, count(*)::int AS n FROM suggestion
WHERE contribution_id = ANY(sqlc.arg('ids')::uuid[]) AND kind = 'SPAN' AND (ref <> 's0' OR payload->>'implicit' = 'false')
  AND status IN ('PENDING','DEFERRED')
GROUP BY contribution_id;

-- name: SetSuggestionResult :exec
-- Somebody answered the claim before its author decided on it: it is published, and theirs to
-- keep, reword or withdraw.
UPDATE suggestion SET result_id = $2 WHERE id = $1;

-- name: ReviewSuggestion :one
UPDATE suggestion
SET status = $2, result_id = $3, reviewed_by = $4, reviewed_at = now(), review_note = $5
WHERE id = $1 AND status IN ('PENDING','DEFERRED')
RETURNING *;
