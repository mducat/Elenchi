-- name: ListQuestionWordings :many
-- Oldest first, each with the arguments and objections that were made while it stood.
WITH w AS (
  SELECT x.*, lead(x.since, 1, 'infinity') OVER (ORDER BY x.number) AS until FROM question_wording x WHERE x.debate_id = $1
)
SELECT w.number, w.text, w.reason, w.model, w.since, u.handle,
  (SELECT count(*) FROM inference i WHERE i.debate_id = w.debate_id AND i.review_status IN ('PROPOSED', 'VALIDATED')
     AND i.created_at < w.until AND (i.created_at >= w.since OR w.number = 1))::int AS arguments,
  (SELECT count(*) FROM conflict c WHERE c.debate_id = w.debate_id AND c.review_status IN ('PROPOSED', 'VALIDATED')
     AND c.created_at < w.until AND (c.created_at >= w.since OR w.number = 1))::int AS objections
FROM w JOIN app_user u ON u.id = w.set_by
ORDER BY w.number;

-- name: KeepFirstWording :exec
-- How the question was first asked, before it changes for the first time.
INSERT INTO question_wording (debate_id, number, text, set_by, since)
SELECT d.id, 1, d.question, d.created_by, d.created_at FROM debate d WHERE d.id = $1
ON CONFLICT DO NOTHING;

-- name: AddQuestionWording :one
INSERT INTO question_wording (debate_id, number, text, reason, model, set_by)
SELECT sqlc.arg('debate_id'), max(number) + 1, sqlc.arg('text'), sqlc.narg('reason'), sqlc.narg('model'), sqlc.arg('set_by')
FROM question_wording WHERE debate_id = sqlc.arg('debate_id')
RETURNING number;

-- name: SetDebateQuestion :one
UPDATE debate SET question = $2 WHERE id = $1 RETURNING *;

-- name: ListWhenAdded :many
-- When the claims of a debate got the words they have in it.
SELECT statement_id, added_at FROM debate_statement WHERE debate_id = $1;

-- name: ListStatementWords :many
SELECT id, text FROM statement WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- name: ListFormerWords :many
-- What some claims said before they were last reworded.
SELECT s.id, p.id AS former_id, p.text FROM statement s
JOIN LATERAL (SELECT f.id, f.text FROM statement f WHERE f.canonical_id = s.canonical_id AND f.version < s.version AND f.text <> s.text
              ORDER BY f.version DESC LIMIT 1) p ON true
WHERE s.id = ANY(sqlc.arg('ids')::uuid[]);

-- name: ListWordingProposals :many
SELECT sqlc.embed(p), u.handle, k.model
FROM wording_proposal p JOIN app_user u ON u.id = p.created_by
LEFT JOIN llm_exchange x ON x.id = p.exchange_id LEFT JOIN llm_key k ON k.id = x.key_id
WHERE p.debate_id = $1
ORDER BY p.statement_id NULLS FIRST, p.created_at, p.id;

-- name: ProposeWording :exec
-- In place of what the same person, or the same exchange, proposed before.
INSERT INTO wording_proposal (id, debate_id, statement_id, text, reason, created_by, exchange_id) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (debate_id, statement_id, created_by, exchange_id) DO UPDATE SET text = EXCLUDED.text, reason = EXCLUDED.reason, created_at = now();

-- name: DeleteWordingProposal :execrows
DELETE FROM wording_proposal WHERE id = $1 AND debate_id = $2;

-- name: DeleteWordingProposalsByUser :exec
DELETE FROM wording_proposal WHERE created_by = $1;
