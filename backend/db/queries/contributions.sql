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
  AND c.redacted_at IS NULL AND c.withdrawn_at IS NULL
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
SELECT c.id, c.reply_to_id, p.text, p.redacted_at, p.withdrawn_at, u.handle AS author_handle, h.id AS statement_id, h.text AS statement_text
FROM contribution c
LEFT JOIN contribution p ON p.id = c.reply_to_id
LEFT JOIN app_user u ON u.id = p.author_id
LEFT JOIN statement s ON s.id = c.reply_to_statement_id
LEFT JOIN statement h ON h.canonical_id = s.canonical_id AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
WHERE c.id = ANY(sqlc.arg('ids')::uuid[])
  AND (c.reply_to_id IS NOT NULL OR c.reply_to_statement_id IS NOT NULL);

-- name: SetContributionReading :exec
-- Whether a post may be read, and the job that does. What the jobs before it read no longer counts.
UPDATE contribution SET extraction_consent = $2, extraction_job_id = $3 WHERE id = $1;

-- name: EditContribution :one
-- What it said until now stays in its history.
WITH former AS (
  INSERT INTO contribution_version (contribution_id, since, text, language)
  SELECT c.id, COALESCE(c.edited_at, c.created_at), c.text, c.language FROM contribution c WHERE c.id = sqlc.arg('id')
)
UPDATE contribution e SET text = sqlc.arg('text'), language = sqlc.arg('language'), edited_at = clock_timestamp()
WHERE e.id = sqlc.arg('id')
RETURNING e.*;

-- name: ListContributionVersions :many
-- What a post said, oldest first, and says now.
SELECT since, text, language FROM contribution_version WHERE contribution_id = sqlc.arg('id')
UNION ALL
SELECT COALESCE(edited_at, created_at)::timestamptz, text, language FROM contribution WHERE id = sqlc.arg('id')
ORDER BY since;

-- name: WithdrawContribution :exec
UPDATE contribution SET withdrawn_at = now() WHERE id = $1;

-- name: PutBackContribution :exec
UPDATE contribution SET withdrawn_at = NULL WHERE id = $1;

-- name: ListLinksOfPost :many
-- The arguments and the objections that a post makes.
SELECT i.id, 'inference'::text AS kind, i.review_status, i.withdrawn_at FROM inference i WHERE i.contribution_id = sqlc.arg('id')::uuid
UNION ALL
SELECT k.id, 'conflict', k.review_status, k.withdrawn_at FROM conflict k WHERE k.contribution_id = sqlc.arg('id')::uuid;

-- name: ClaimPostIsAbout :one
-- What a post its author decided on is about: the claim its arguments and its objections bear on
-- most, among those it did not make.
SELECT h.id, h.text FROM (
  SELECT i.conclusion_id AS claim_id FROM inference i WHERE i.contribution_id = sqlc.arg('id')::uuid AND i.review_status <> 'RETRACTED'
  UNION ALL
  SELECT k.target_statement_id FROM conflict k WHERE k.contribution_id = sqlc.arg('id')::uuid AND k.review_status <> 'RETRACTED'
) l
JOIN contribution c ON c.id = sqlc.arg('id')
JOIN statement s ON s.id = l.claim_id
JOIN statement root ON root.id = s.canonical_id
JOIN statement h ON h.canonical_id = s.canonical_id
WHERE h.status <> 'RETRACTED' AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
  AND (root.created_by IS DISTINCT FROM c.author_id OR root.created_at < c.created_at)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden m WHERE m.target_type = 'statement' AND m.target_id = h.id)
GROUP BY h.id
ORDER BY count(*) DESC, h.created_at
LIMIT 1;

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

-- name: DeleteFormerTextsByAuthor :exec
DELETE FROM contribution_version WHERE contribution_id IN (SELECT id FROM contribution WHERE author_id = $1);

-- name: RedactQuotesByAuthor :exec
UPDATE occurrence SET quote = '[redacted]' WHERE contribution_id IN (SELECT id FROM contribution WHERE author_id = $1);

-- name: ListTextsByAuthor :many
-- What somebody wrote besides their posts as they are now.
SELECT x.* FROM (
  SELECT 'CLAIM'::text AS kind, s.id AS about, s.text, s.created_at AS written_at FROM statement s WHERE s.created_by = sqlc.arg('author')::uuid
  UNION ALL SELECT 'FORMER_TEXT', v.contribution_id, v.text, v.since FROM contribution_version v JOIN contribution c ON c.id = v.contribution_id
    WHERE c.author_id = sqlc.arg('author')
  UNION ALL SELECT 'OBJECTION', k.id, k.rationale, k.created_at FROM conflict k WHERE k.created_by = sqlc.arg('author') AND k.rationale IS NOT NULL
  UNION ALL SELECT 'REVIEW', COALESCE(r.inference_id, r.conflict_id), r.reason, r.created_at FROM review r
    WHERE r.reviewer_id = sqlc.arg('author') AND r.reason IS NOT NULL
  UNION ALL SELECT 'REPLY', COALESCE(r.inference_id, r.conflict_id), r.reply, r.created_at FROM review r
    LEFT JOIN inference i ON i.id = r.inference_id LEFT JOIN conflict k ON k.id = r.conflict_id
    WHERE r.reply IS NOT NULL AND sqlc.arg('author') IN (i.created_by, k.created_by)
  UNION ALL SELECT 'RESEARCH', t.id, concat_ws(E'\n', t.title, NULLIF(t.description, ''), t.closure_criteria), t.created_at
    FROM research_task t WHERE t.created_by = sqlc.arg('author')
  UNION ALL SELECT 'OUTCOME', o.task_id, o.note, o.created_at FROM research_outcome o WHERE o.created_by = sqlc.arg('author')
  UNION ALL SELECT 'REOPENING', c.debate_id, c.reopened_for, c.reopened_at FROM conclusion c WHERE c.reopened_by = sqlc.arg('author')
  UNION ALL SELECT 'WORDING', w.debate_id, concat_ws(E'\n', w.text, w.reason), w.since FROM question_wording w WHERE w.set_by = sqlc.arg('author')
  UNION ALL SELECT 'WORDING', p.debate_id, concat_ws(E'\n', p.text, p.reason), p.created_at FROM wording_proposal p WHERE p.created_by = sqlc.arg('author')
  UNION ALL SELECT 'GRANTED', g.statement_id, g.granted, g.created_at FROM thesis_step g WHERE g.created_by = sqlc.arg('author') AND g.granted IS NOT NULL
  UNION ALL SELECT 'NOTE', t.debate_id, t.note, t.created_at FROM llm_turn t WHERE t.author_id = sqlc.arg('author') AND t.note IS NOT NULL
  UNION ALL SELECT 'STANCE', i.debate_id, concat_ws(E'\n', s.proposes, s.reason), t.created_at FROM llm_turn t JOIN llm_issue i ON i.exchange_id = t.exchange_id
    JOIN llm_stance s ON s.issue_id = i.id AND s.camp = t.camp AND s.turn = t.number WHERE t.author_id = sqlc.arg('author') AND (s.reason IS NOT NULL OR s.proposes IS NOT NULL)
  UNION ALL SELECT 'FACT', a.debate_id, a.text, a.created_at FROM fact_check_answer a WHERE sqlc.arg('author') IN (a.user_id, a.author_id)
  UNION ALL SELECT 'FACT', a.debate_id, a.text, a.created_at FROM starting_fact_dispute a WHERE sqlc.arg('author') IN (a.user_id, a.author_id)
  UNION ALL SELECT 'IDEA', i.id, i.definition, i.defined_at FROM idea i WHERE i.defined_by = sqlc.arg('author') AND i.definition <> ''
  UNION ALL SELECT 'CALCULATION', c.debate_id, c.first::text, c.created_at FROM calculation c WHERE c.author_id = sqlc.arg('author') AND c.model IS NULL
  UNION ALL SELECT 'CALCULATION', v.debate_id, concat_ws(E'\n', v.name, v.answer, v.reading, v.first_changes::text), v.created_at FROM calculation_version v
    WHERE v.author_id = sqlc.arg('author') AND v.model IS NULL
  UNION ALL SELECT 'CALCULATION', k.debate_id, k.text, k.created_at FROM calculation_critique k WHERE k.author_id = sqlc.arg('author') AND k.model IS NULL
  UNION ALL SELECT 'CALCULATION', k.debate_id, k.reply, k.replied_at FROM calculation_critique k WHERE k.replied_by = sqlc.arg('author') AND k.reply IS NOT NULL AND k.reply_model IS NULL
  UNION ALL SELECT 'PREDICTION', p.debate_id, concat_ws(E'\n', p.measure, p.start, p.void_if), p.created_at FROM prediction p WHERE p.author_id = sqlc.arg('author') AND p.model IS NULL
  UNION ALL SELECT 'PREDICTION', p.debate_id, p.result_note, p.result_at FROM prediction p WHERE p.result_by = sqlc.arg('author') AND p.result_note IS NOT NULL AND p.result_model IS NULL
  UNION ALL SELECT 'PREDICTION', p.debate_id, p.settled_why, p.settled_at FROM prediction p WHERE p.settled_by = sqlc.arg('author') AND p.settled_why IS NOT NULL
  UNION ALL SELECT 'PREDICTION', f.debate_id, concat_ws(E'\n', f.side, f.why), f.written_at FROM prediction_forecast f WHERE f.author_id = sqlc.arg('author') AND f.model IS NULL
  UNION ALL SELECT 'PREDICTION', f.debate_id, f.afterwards, f.written_at FROM prediction_forecast f WHERE f.author_id = sqlc.arg('author') AND f.afterwards IS NOT NULL
  UNION ALL SELECT 'PREDICTION', o.debate_id, o.text, o.created_at FROM prediction_objection o WHERE o.author_id = sqlc.arg('author') AND o.model IS NULL
  UNION ALL SELECT 'PREDICTION', o.debate_id, o.reply, o.replied_at FROM prediction_objection o WHERE o.replied_by = sqlc.arg('author') AND o.reply IS NOT NULL AND o.reply_model IS NULL
) x
ORDER BY x.written_at;

-- name: CountOccurrencesByContribution :many
SELECT contribution_id, count(*)::int AS n
FROM occurrence WHERE contribution_id = ANY(sqlc.arg('ids')::uuid[])
GROUP BY contribution_id;

-- name: ContributionSignals :many
-- Information-value signals per contribution (§12.5); shown separately, never scored. They follow
-- the claims of a post in all their wordings.
WITH said AS (
  SELECT o.contribution_id, v.id, v.kind, NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = v.id) AS current
  FROM occurrence o JOIN statement s ON s.id = o.statement_id JOIN statement v ON v.canonical_id = s.canonical_id
  WHERE o.contribution_id = ANY(sqlc.arg('ids')::uuid[]) AND NOT claim_withdrawn(s.id)
)
SELECT c.id,
  EXISTS (SELECT 1 FROM said x JOIN statement_source ss ON ss.statement_id = x.id
          WHERE x.contribution_id = c.id AND source_shown_in(ss.group_id, c.debate_id)) AS sourced,
  EXISTS (SELECT 1 FROM said x JOIN critical_question cq ON cq.answer_statement_id = x.id WHERE x.contribution_id = c.id) AS answers_cq,
  EXISTS (SELECT 1 FROM said x JOIN conflict cf ON cf.source_statement_id = x.id
          WHERE x.contribution_id = c.id AND cf.review_status <> 'RETRACTED') AS objection,
  EXISTS (SELECT 1 FROM said x WHERE x.contribution_id = c.id AND x.current AND x.kind IN ('DEF','QUAL')) AS clarification
FROM contribution c
WHERE c.id = ANY(sqlc.arg('ids')::uuid[]);

-- name: ContributionAnswers :many
-- The critical questions a contribution answers (through the claims it states), with
-- the conclusion each question bears on: the context a reader needs in the discussion.
SELECT DISTINCT o.contribution_id, cq.id AS question_id, cq.catalog_id, cq.prompt, i.conclusion_id, h.text AS conclusion_text, cq.created_at
FROM occurrence o
JOIN statement said ON said.id = o.statement_id
JOIN statement a ON a.canonical_id = said.canonical_id
JOIN critical_question cq ON cq.answer_statement_id = a.id
JOIN inference i ON i.id = cq.inference_id
JOIN statement s ON s.id = i.conclusion_id
JOIN statement h ON h.canonical_id = s.canonical_id AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
WHERE o.contribution_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY o.contribution_id, cq.created_at;
