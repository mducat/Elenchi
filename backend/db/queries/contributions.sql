-- name: CreateContribution :one
INSERT INTO contribution (id, debate_id, author_id, text, language, visibility, extraction_consent)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetContribution :one
SELECT * FROM contribution WHERE id = $1;

-- name: SetContributionJob :exec
UPDATE contribution SET extraction_job_id = $2 WHERE id = $1;

-- name: ListContributionsByDebate :many
SELECT c.*, u.handle AS author_handle
FROM contribution c JOIN app_user u ON u.id = c.author_id
WHERE c.debate_id = $1
  AND c.visibility = 'PUBLIC'
  AND (sqlc.narg('before')::timestamptz IS NULL OR c.created_at < sqlc.narg('before'))
ORDER BY c.created_at DESC
LIMIT $2;

-- name: ListContributionsByAuthor :many
SELECT * FROM contribution WHERE author_id = $1 ORDER BY created_at;

-- name: RedactContributionsByAuthor :exec
UPDATE contribution SET text = '[redacted]', redacted_at = now()
WHERE author_id = $1 AND redacted_at IS NULL;

-- name: CountOccurrencesByContribution :many
SELECT contribution_id, count(*)::int AS n
FROM occurrence WHERE contribution_id = ANY(sqlc.arg('ids')::uuid[])
GROUP BY contribution_id;

-- name: ContributionSignals :many
-- Information-value signals per contribution (§12.5); shown separately, never scored.
SELECT c.id,
  EXISTS (SELECT 1 FROM occurrence o JOIN statement_source ss ON ss.statement_id = o.statement_id
          WHERE o.contribution_id = c.id) AS sourced,
  EXISTS (SELECT 1 FROM occurrence o JOIN critical_question cq ON cq.answer_statement_id = o.statement_id
          WHERE o.contribution_id = c.id) AS answers_cq,
  EXISTS (SELECT 1 FROM occurrence o JOIN conflict cf ON cf.source_statement_id = o.statement_id
          WHERE o.contribution_id = c.id) AS objection,
  EXISTS (SELECT 1 FROM occurrence o JOIN statement s ON s.id = o.statement_id
          WHERE o.contribution_id = c.id AND s.kind IN ('DEF','QUAL')) AS clarification
FROM contribution c
WHERE c.id = ANY(sqlc.arg('ids')::uuid[]);

-- name: ContributionAnswers :many
-- The critical questions a contribution answers (through the claims it states), with
-- the conclusion each question bears on: the context a reader needs in the discussion.
SELECT o.contribution_id, cq.id AS question_id, cq.catalog_id, cq.prompt, i.conclusion_id, s.text AS conclusion_text
FROM occurrence o
JOIN critical_question cq ON cq.answer_statement_id = o.statement_id
JOIN inference i ON i.id = cq.inference_id
JOIN statement s ON s.id = i.conclusion_id
WHERE o.contribution_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY o.contribution_id, cq.created_at;
