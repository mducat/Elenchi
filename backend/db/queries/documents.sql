-- The file of a document is read by GetDocumentFile only.

-- name: ListDocuments :many
SELECT d.id, d.debate_id, d.name, d.kind, d.size, d.pages, d.passages, d.sheets, d.added_by, d.created_at, u.handle,
       (SELECT count(*) FROM document_citation c WHERE c.document_id = d.id)::int AS citations
FROM document d JOIN app_user u ON u.id = d.added_by
WHERE d.debate_id = sqlc.arg('debate_id') AND d.id = COALESCE(sqlc.narg('id'), d.id)
ORDER BY d.created_at, d.id;

-- name: CountDocuments :one
SELECT count(*)::int FROM document WHERE debate_id = $1;

-- name: GetDocumentFile :one
SELECT name, data FROM document WHERE id = $1 AND debate_id = $2;

-- name: CreateDocument :exec
INSERT INTO document (id, debate_id, name, kind, data, size, pages, passages, sheets, added_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: AddPassages :exec
INSERT INTO document_passage (document_id, position, page, number, heading, title, text)
SELECT sqlc.arg('document_id')::uuid, unnest(sqlc.arg('positions')::int[]), unnest(sqlc.arg('pages')::int[]), unnest(sqlc.arg('numbers')::int[]),
       unnest(sqlc.arg('headings')::text[]), unnest(sqlc.arg('titles')::boolean[]), unnest(sqlc.arg('texts')::text[]);

-- name: AddRows :exec
INSERT INTO document_row (document_id, sheet, row, cells)
SELECT sqlc.arg('document_id')::uuid, unnest(sqlc.arg('sheets')::int[]), unnest(sqlc.arg('rows')::int[]), unnest(sqlc.arg('cells')::text[])::jsonb;

-- name: DeleteDocument :execrows
DELETE FROM document WHERE id = $1 AND debate_id = $2;

-- name: ListPassages :many
SELECT * FROM document_passage WHERE document_id = $1 AND position >= sqlc.arg('first')::int ORDER BY position LIMIT sqlc.arg('max_results');

-- name: FindPassages :many
SELECT * FROM document_passage WHERE document_id = $1 AND position(lower(sqlc.arg('words')::text) IN lower(text)) > 0 ORDER BY position LIMIT sqlc.arg('max_results');

-- name: FindRows :many
SELECT r.* FROM document_row r
WHERE r.document_id = $1 AND r.sheet = $2 AND EXISTS (SELECT 1 FROM jsonb_array_elements(r.cells) c WHERE position(lower(sqlc.arg('words')::text) IN lower(c->>'s')) > 0)
ORDER BY r.row LIMIT sqlc.arg('max_results');

-- name: ListRows :many
SELECT * FROM document_row WHERE document_id = $1 AND sheet = $2 AND row BETWEEN sqlc.arg('first')::int AND sqlc.arg('last')::int ORDER BY row;

-- name: CreateDocumentCitation :exec
INSERT INTO document_citation (id, debate_id, statement_id, document_id, position, quote, sheet, cells, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) ON CONFLICT DO NOTHING;

-- name: ListDocumentCitations :many
-- Those of a document, or of a claim in the private debates of the viewer's groups.
SELECT c.*, d.name, d.kind, d.sheets, p.page, p.number, p.heading, u.handle, h.id AS current_id, h.text AS claim, g.title AS debate_title
FROM document_citation c
JOIN debate g ON g.id = c.debate_id AND g.visibility = 'PRIVATE'
JOIN group_member m ON m.group_id = g.group_id AND m.user_id = sqlc.arg('viewer')
JOIN app_user u ON u.id = c.created_by
JOIN LATERAL (SELECT s.id, s.text FROM statement s WHERE s.canonical_id = c.statement_id ORDER BY s.version DESC LIMIT 1) h ON true
LEFT JOIN document d ON d.id = c.document_id
LEFT JOIN document_passage p ON p.document_id = c.document_id AND p.position = c.position
WHERE c.document_id = sqlc.narg('document') OR c.statement_id = sqlc.narg('claim')
ORDER BY c.created_at, c.id;

-- name: GetDocumentCitation :one
SELECT * FROM document_citation WHERE id = $1 AND debate_id = $2;

-- name: DeleteDocumentCitation :exec
DELETE FROM document_citation WHERE id = $1;
