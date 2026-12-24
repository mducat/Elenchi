-- name: CreateStatement :one
INSERT INTO statement (id, canonical_id, text, kind, language, granularity, scope, structured,
                       status, version, revision_reason, created_by, supersedes)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: GetStatement :one
SELECT * FROM statement WHERE id = $1;

-- name: ListStatementVersions :many
SELECT * FROM statement WHERE canonical_id = $1 ORDER BY version;

-- name: IsSuperseded :one
SELECT EXISTS (SELECT 1 FROM statement WHERE supersedes = $1);

-- name: AddDebateStatement :exec
INSERT INTO debate_statement (debate_id, statement_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListDebateStatements :many
-- Current (non-superseded) versions of every statement attached to the debate.
SELECT s.* FROM statement s
JOIN debate_statement ds ON ds.statement_id = s.id
WHERE ds.debate_id = $1
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
ORDER BY s.created_at
LIMIT $2;

-- name: CreateOccurrence :exec
-- A passage states a claim once, whoever says so.
INSERT INTO occurrence (id, contribution_id, statement_id, span_start, span_end, quote, created_by)
SELECT $1, $2, $3, $4, $5, $6, $7
WHERE NOT EXISTS (SELECT 1 FROM occurrence WHERE contribution_id = $2 AND statement_id = $3 AND span_start = $4 AND span_end = $5);

-- name: ListOccurrencesByStatement :many
SELECT o.*, c.debate_id, c.author_id
FROM occurrence o JOIN contribution c ON c.id = o.contribution_id
WHERE o.statement_id = ANY(sqlc.arg('statement_ids')::uuid[])
ORDER BY o.created_at;

-- name: FindSimilarStatements :many
-- Lexical recall only (pg_trgm); results are *candidates* for human review (§6.4), among the
-- claims the viewer can see: those of public debates when there is none.
SELECT s.id, s.text, s.kind, similarity(s.text, sqlc.arg('text')::text)::float8 AS score
FROM statement s
WHERE s.text % sqlc.arg('text')::text
  AND s.id <> sqlc.arg('exclude_id')::uuid
  AND EXISTS (SELECT 1 FROM debate_statement ds JOIN debate d ON d.id = ds.debate_id
              WHERE ds.statement_id = s.id AND (d.visibility = 'PUBLIC'
                OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer'))))
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
ORDER BY score DESC
LIMIT sqlc.arg('max_results');

-- name: FindSimilarStatementsInDebate :many
-- Same recall restricted to one debate: a reply restating a claim of this debate must find
-- it even when copies elsewhere score higher (they would fill the global top-N).
SELECT s.id, s.text, s.kind, similarity(s.text, sqlc.arg('text')::text)::float8 AS score
FROM statement s
JOIN debate_statement ds ON ds.statement_id = s.id
WHERE ds.debate_id = sqlc.arg('debate_id')::uuid
  AND s.text % sqlc.arg('text')::text
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
ORDER BY score DESC
LIMIT sqlc.arg('max_results');

-- name: CreateStatementRelation :one
INSERT INTO statement_relation (id, kind, from_id, to_id, review_status, evidence, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListStatementRelations :many
SELECT * FROM statement_relation
WHERE from_id = ANY(sqlc.arg('ids')::uuid[]) OR to_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY created_at;

-- name: CopyDebateMembership :exec
INSERT INTO debate_statement (debate_id, statement_id)
SELECT debate_id, sqlc.arg('new_id')::uuid FROM debate_statement WHERE statement_id = sqlc.arg('old_id')::uuid
ON CONFLICT DO NOTHING;

-- name: ResolveCurrentVersions :many
-- Maps any version id to the current head of its version chain.
SELECT s.id AS version_id, h.id AS current_id
FROM statement s
JOIN statement h ON h.canonical_id = s.canonical_id
WHERE s.id = ANY(sqlc.arg('ids')::uuid[])
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id);

-- name: ListDebateSourceLinks :many
SELECT ss.statement_id, ss.source_id, ss.independence_group, src.hierarchy_level
FROM statement_source ss
JOIN source src ON src.id = ss.source_id
JOIN debate_statement ds ON ds.statement_id = ss.statement_id
WHERE ds.debate_id = $1;

-- name: ListDebateStatementRelations :many
SELECT r.* FROM statement_relation r
WHERE EXISTS (SELECT 1 FROM debate_statement ds WHERE ds.debate_id = $1 AND ds.statement_id = r.from_id)
ORDER BY r.created_at;

-- name: ListDebateSources :many
SELECT ss.statement_id, ss.role, src.id, src.title, src.hierarchy_level
FROM statement_source ss
JOIN source src ON src.id = ss.source_id
JOIN debate_statement ds ON ds.statement_id = ss.statement_id
WHERE ds.debate_id = $1;

-- name: ListStatementDebates :many
-- Debates a statement belongs to, through any version of its chain.
SELECT DISTINCT ds.debate_id FROM debate_statement ds
WHERE ds.statement_id = ANY(sqlc.arg('statement_ids')::uuid[]);

-- name: SearchStatements :many
-- Claims matching a query, across the debates the viewer can see (current versions,
-- hidden text excluded). Substring matches first, then trigram similarity.
SELECT s.id, s.text, s.kind::text AS kind,
       similarity(s.text, sqlc.arg('q')::text)::float8 AS score,
       (s.text ILIKE sqlc.arg('pattern')::text)::bool AS exact,
       array_agg(DISTINCT d.id)::uuid[] AS debate_ids
FROM statement s
JOIN debate_statement ds ON ds.statement_id = s.id
JOIN debate d ON d.id = ds.debate_id
WHERE (d.visibility = 'PUBLIC'
       OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
  AND (s.text ILIKE sqlc.arg('pattern')::text OR s.text % sqlc.arg('q')::text)
GROUP BY s.id
ORDER BY exact DESC, score DESC, s.created_at DESC
LIMIT sqlc.arg('max_results');

-- name: ListPublicStatements :many
-- Latest current statements of public debates, one row per debate, to compare a text with.
SELECT s.id, s.text, s.language, d.id AS debate_id, d.title AS debate_title
FROM statement s
JOIN debate_statement ds ON ds.statement_id = s.id
JOIN debate d ON d.id = ds.debate_id
WHERE d.visibility = 'PUBLIC'
  AND s.language LIKE sqlc.arg('language')::text || '%'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
ORDER BY s.created_at DESC, s.id, d.created_at
LIMIT sqlc.arg('max_results');
