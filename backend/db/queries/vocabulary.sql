-- name: ListVocabularyTerms :many
-- Shared terms and those of one debate, shared first.
SELECT * FROM vocabulary_term
WHERE debate_id IS NULL OR debate_id = sqlc.narg('debate_id')
ORDER BY debate_id NULLS FIRST, key;

-- name: ListVocabularyLabels :many
SELECT l.id, l.term_id, l.label, l.created_by, u.handle AS author
FROM vocabulary_label l
JOIN vocabulary_term t ON t.id = l.term_id
LEFT JOIN app_user u ON u.id = l.created_by
WHERE t.debate_id IS NULL OR t.debate_id = sqlc.narg('debate_id')
ORDER BY l.position, l.created_at, l.label;

-- name: ListVocabularyLinks :many
SELECT k.* FROM vocabulary_link k
JOIN vocabulary_term t ON t.id = k.term_id
WHERE t.debate_id IS NULL OR t.debate_id = sqlc.narg('debate_id')
ORDER BY k.kind, k.target_key;

-- name: UpsertVocabularyTerm :one
INSERT INTO vocabulary_term (debate_id, key, kind, definition, attributes)
VALUES (sqlc.narg('debate_id'), sqlc.arg('key'), sqlc.arg('kind'), sqlc.arg('definition'), sqlc.arg('attributes'))
ON CONFLICT (debate_id, key) DO UPDATE
SET kind = EXCLUDED.kind, definition = EXCLUDED.definition, attributes = EXCLUDED.attributes
RETURNING *;

-- name: AddVocabularyLabel :one
INSERT INTO vocabulary_label (term_id, label, position, created_by)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: AddVocabularyLink :exec
INSERT INTO vocabulary_link (term_id, kind, target_key) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: DeleteSharedVocabularyExcept :exec
DELETE FROM vocabulary_term WHERE debate_id IS NULL AND NOT (key = ANY(sqlc.arg('keys')::text[]));

-- name: ClearVocabularyLabels :exec
DELETE FROM vocabulary_label WHERE term_id = $1;

-- name: ClearVocabularyLinks :exec
DELETE FROM vocabulary_link WHERE term_id = $1;

-- name: GetDebateVocabularyLabel :one
SELECT l.* FROM vocabulary_label l
JOIN vocabulary_term t ON t.id = l.term_id
WHERE l.id = sqlc.arg('id') AND t.debate_id = sqlc.arg('debate_id')::uuid;

-- name: DeleteVocabularyLabel :exec
DELETE FROM vocabulary_label WHERE id = $1;

-- name: DeleteVocabularyTermWithoutLabel :exec
DELETE FROM vocabulary_term t
WHERE t.id = $1 AND NOT EXISTS (SELECT 1 FROM vocabulary_label l WHERE l.term_id = t.id);

-- name: LockSharedVocabulary :exec
-- Two migrations started together must not write the dictionary at the same time.
SELECT pg_advisory_xact_lock(hashtext('vocabulary'));
