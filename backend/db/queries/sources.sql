-- name: CreateSource :one
INSERT INTO source (id, source_type, hierarchy_level, title, publisher, uri, published_at,
                    retrieved_at, citation, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: AttachSource :exec
INSERT INTO statement_source (statement_id, source_id, role, locator, independence_group, created_by)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListSourcesForStatements :many
SELECT ss.statement_id, ss.role, ss.locator, ss.independence_group, sqlc.embed(source)
FROM statement_source ss JOIN source ON source.id = ss.source_id
WHERE ss.statement_id = ANY(sqlc.arg('statement_ids')::uuid[])
ORDER BY ss.created_at;
