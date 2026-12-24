-- name: CreateContribution :one
INSERT INTO contribution (id, debate_id, author_id, text, language, visibility, extraction_consent, reply_to_id, reply_to_statement_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetContribution :one
SELECT * FROM contribution WHERE id = $1;

-- name: LockContribution :one
SELECT * FROM contribution WHERE id = $1 FOR UPDATE;

-- name: FirstContributionStating :one
-- The first post of a debate that states a claim, in any of its wordings.
SELECT c.* FROM contribution c
JOIN occurrence o ON o.contribution_id = c.id
JOIN statement s ON s.id = o.statement_id
JOIN statement x ON x.canonical_id = s.canonical_id
WHERE x.id = sqlc.arg('statement_id') AND c.debate_id = sqlc.arg('debate_id')
  AND c.redacted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'contribution' AND h.target_id = c.id)
ORDER BY c.created_at
LIMIT 1;

-- name: ListContributionClaims :many
-- The claims posts make or report, in their current wording and in the order of the text.
SELECT o.contribution_id, h.id AS statement_id, h.text, h.kind, min(o.span_start)::int AS position
FROM occurrence o
JOIN statement s ON s.id = o.statement_id
JOIN statement h ON h.canonical_id = s.canonical_id
WHERE o.contribution_id = ANY(sqlc.arg('ids')::uuid[])
  AND h.status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden m WHERE m.target_type = 'statement' AND m.target_id = h.id)
GROUP BY o.contribution_id, h.id
ORDER BY o.contribution_id, position, h.created_at;

-- name: ListRepliedTo :many
-- What the replies among some posts answer: the post, and the claim if one was picked.
SELECT c.id, c.reply_to_id, p.text, u.handle AS author_handle, h.id AS statement_id, h.text AS statement_text
FROM contribution c
LEFT JOIN contribution p ON p.id = c.reply_to_id
LEFT JOIN app_user u ON u.id = p.author_id
LEFT JOIN statement s ON s.id = c.reply_to_statement_id
LEFT JOIN statement h ON h.canonical_id = s.canonical_id AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
WHERE c.id = ANY(sqlc.arg('ids')::uuid[])
  AND (c.reply_to_id IS NOT NULL OR c.reply_to_statement_id IS NOT NULL);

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
          WHERE o.contribution_id = c.id AND cf.review_status <> 'RETRACTED') AS objection,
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
