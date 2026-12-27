-- name: CreateSource :one
INSERT INTO source (id, source_type, hierarchy_level, title, publisher, uri, published_at,
                    retrieved_at, citation, created_by, correction_status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: AttachSource :exec
-- It stays in the group of who adds it when they debate this claim in private.
INSERT INTO statement_source (statement_id, source_id, role, locator, independence_group, created_by, group_id)
VALUES ($1, $2, $3, $4, $5, $6, source_group($1, $6, now()));

-- name: ListSourcesForStatements :many
-- As a debate has them, or as the viewer can see them when none is given.
SELECT ss.statement_id, ss.role, ss.locator, ss.independence_group, g.name AS group_name, sqlc.embed(source)
FROM statement_source ss JOIN source ON source.id = ss.source_id LEFT JOIN debate_group g ON g.id = ss.group_id
WHERE ss.statement_id = ANY(sqlc.arg('statement_ids')::uuid[])
  AND CASE WHEN sqlc.narg('debate')::uuid IS NULL THEN source_shown_to(ss.group_id, sqlc.narg('viewer')::uuid)
           ELSE source_shown_in(ss.group_id, sqlc.narg('debate')::uuid) END
ORDER BY ss.created_at;

-- name: ListSourcesOfClaims :many
-- The sources given for some claims in any of their wordings.
SELECT v.id AS claim_id, ss.role, sqlc.embed(source)
FROM statement v JOIN statement w ON w.canonical_id = v.canonical_id
JOIN statement_source ss ON ss.statement_id = w.id
JOIN source ON source.id = ss.source_id
WHERE v.id = ANY(sqlc.arg('claims')::uuid[])
ORDER BY ss.created_at, source.id;
