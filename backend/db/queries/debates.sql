-- name: CreateDebate :one
INSERT INTO debate (id, title, question, kind, language, visibility, created_by, group_id, themes)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: SetDebateThemes :one
UPDATE debate SET themes = $2 WHERE id = $1 RETURNING *;

-- name: SetDebateLanguage :exec
-- Its sub-questions go with it.
UPDATE debate SET language = $2 WHERE id = $1 OR parent_id = $1;

-- name: SetDebateSettings :one
UPDATE debate SET settings = $2 WHERE id = $1 RETURNING *;

-- name: GetDebate :one
SELECT * FROM debate WHERE id = $1;

-- name: ListDebates :many
SELECT * FROM debate
WHERE visibility = 'PUBLIC'
  AND (sqlc.narg('before')::timestamptz IS NULL OR created_at < sqlc.narg('before'))
ORDER BY created_at DESC
LIMIT $1;

-- name: ListDebateAuthorship :many
-- Who proposed each statement, inference and objection (for plain-language summaries), oldest first.
SELECT 'STATEMENT'::text AS kind, s.id, u.handle, s.created_at
FROM statement s
JOIN debate_statement ds ON ds.statement_id = s.id
JOIN app_user u ON u.id = s.created_by
WHERE ds.debate_id = sqlc.arg('debate_id')
UNION ALL
SELECT 'INFERENCE'::text, i.id, u.handle, i.created_at
FROM inference i JOIN app_user u ON u.id = i.created_by
WHERE i.debate_id = sqlc.arg('debate_id')
UNION ALL
SELECT 'CONFLICT'::text, c.id, u.handle, c.created_at
FROM conflict c JOIN app_user u ON u.id = c.created_by
WHERE c.debate_id = sqlc.arg('debate_id')
ORDER BY created_at, id;
