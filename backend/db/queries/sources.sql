-- name: CreateSource :one
INSERT INTO source (id, source_type, hierarchy_level, title, publisher, uri, published_at,
                    retrieved_at, citation, created_by, correction_status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: AttachSource :exec
INSERT INTO statement_source (statement_id, source_id, role, locator, independence_group, created_by)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListSourcesForStatements :many
SELECT ss.statement_id, ss.role, ss.locator, ss.independence_group, sqlc.embed(source)
FROM statement_source ss JOIN source ON source.id = ss.source_id
WHERE ss.statement_id = ANY(sqlc.arg('statement_ids')::uuid[])
ORDER BY ss.created_at;

-- name: ListSourcesOfClaims :many
-- The sources given for some claims in any of their wordings.
SELECT v.id AS claim_id, ss.role, sqlc.embed(source)
FROM statement v JOIN statement w ON w.canonical_id = v.canonical_id
JOIN statement_source ss ON ss.statement_id = w.id
JOIN source ON source.id = ss.source_id
WHERE v.id = ANY(sqlc.arg('claims')::uuid[])
ORDER BY ss.created_at, source.id;
