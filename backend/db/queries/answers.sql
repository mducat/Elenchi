-- name: ListDebateAnswers :many
-- The possible answers of a debate in order, each with the current version of its statement.
SELECT a.statement_id, a.created_by, h.id AS current_id, h.text
FROM debate_answer a
JOIN statement h ON h.canonical_id = a.statement_id
WHERE a.debate_id = $1
  AND h.status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
ORDER BY a.position, a.created_at, a.statement_id;

-- name: AddDebateAnswer :execrows
-- Last in the list. Any version of the statement stands for all of them.
INSERT INTO debate_answer (debate_id, statement_id, position, created_by)
SELECT sqlc.arg('debate_id'), s.canonical_id::uuid,
       (SELECT COALESCE(max(x.position) + 1, 0) FROM debate_answer x WHERE x.debate_id = sqlc.arg('debate_id')),
       sqlc.arg('created_by')
FROM statement s
WHERE s.id = sqlc.arg('statement_id')
ON CONFLICT (debate_id, statement_id) DO NOTHING;

-- name: RemoveDebateAnswer :execrows
DELETE FROM debate_answer WHERE debate_id = $1 AND statement_id = $2;

-- name: GetDebateStatement :one
-- The current version of a statement of the debate, given any of its versions.
SELECT h.* FROM statement s
JOIN statement h ON h.canonical_id = s.canonical_id
JOIN debate_statement ds ON ds.statement_id = h.id
WHERE s.id = sqlc.arg('statement_id') AND ds.debate_id = sqlc.arg('debate_id')
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id);

-- name: FindDebateStatementByText :one
-- A statement of the debate worded the same way, give or take case, spaces and punctuation.
SELECT s.* FROM statement s
JOIN debate_statement ds ON ds.statement_id = s.id
WHERE ds.debate_id = sqlc.arg('debate_id')
  AND btrim(regexp_replace(lower(s.text), '[^[:alnum:]%]+', ' ', 'g')) = btrim(regexp_replace(lower(sqlc.arg('text')::text), '[^[:alnum:]%]+', ' ', 'g'))
  AND s.status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
ORDER BY s.created_at
LIMIT 1;
