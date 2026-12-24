-- name: CreateSuggestion :one
INSERT INTO suggestion (id, contribution_id, job_id, kind, ref, payload, confidence, provenance)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (job_id, kind, ref) DO UPDATE SET payload = suggestion.payload
RETURNING *;

-- name: ListSuggestionsByContribution :many
-- What is read in a post as it is now.
SELECT g.* FROM suggestion g JOIN contribution c ON c.id = g.contribution_id AND c.extraction_job_id = g.job_id
WHERE c.id = $1
ORDER BY g.kind, length(g.ref), g.ref; -- s2 before s10

-- name: ListFormerSuggestions :many
-- What was read in a post before its author edited it, oldest first.
SELECT * FROM suggestion WHERE contribution_id = $1 AND job_id <> $2 ORDER BY created_at, kind, length(ref), ref;

-- name: GetSuggestion :one
SELECT * FROM suggestion WHERE id = $1;

-- name: CountPendingClaims :many
-- Claims read in posts, as they are now, that their author has not decided on yet, or else the links
-- between those decided on before. The one a post answers, s0, counts when the post says it too.
SELECT g.contribution_id, COALESCE(NULLIF(count(*) FILTER (WHERE g.kind = 'SPAN'), 0), count(*))::int AS n
FROM suggestion g JOIN contribution c ON c.id = g.contribution_id AND c.extraction_job_id = g.job_id
WHERE c.id = ANY(sqlc.arg('ids')::uuid[]) AND g.status IN ('PENDING','DEFERRED')
  AND (g.kind = 'SPAN' AND (g.ref <> 's0' OR g.payload->>'implicit' = 'false')
       OR g.kind = 'INFERENCE' OR g.kind = 'RELATION' AND g.payload->>'to_ref' IS NOT NULL)
GROUP BY g.contribution_id;

-- name: SetSuggestionResult :exec
-- Somebody answered the claim before its author decided on it: it is published, and theirs to
-- keep, reword or withdraw.
UPDATE suggestion SET result_id = $2 WHERE id = $1;

-- name: ReviewSuggestion :one
UPDATE suggestion
SET status = $2, result_id = $3, reviewed_by = $4, reviewed_at = now(), review_note = $5
WHERE id = $1 AND status IN ('PENDING','DEFERRED')
RETURNING *;

-- name: DeleteSuggestionsByAuthor :exec
DELETE FROM suggestion WHERE contribution_id IN (SELECT id FROM contribution WHERE author_id = $1);

-- name: RedactAnsweredClaimsByAuthor :exec
-- The posts that answer what somebody's posts say keep a copy of it until it is published.
UPDATE suggestion SET payload = jsonb_set(payload, '{canonical_text}', '"[redacted]"')
WHERE kind = 'SPAN' AND result_id IS NULL
  AND payload->'source'->>'contribution_id' IN (SELECT id::text FROM contribution WHERE author_id = $1);
