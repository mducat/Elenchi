-- name: ListConcepts :many
SELECT c.*, u.handle FROM debate_concept c LEFT JOIN app_user u ON u.id = c.created_by
WHERE c.debate_id = $1 ORDER BY c.created_at, c.id;

-- name: GetConcept :one
SELECT * FROM debate_concept WHERE id = $1 AND debate_id = $2;

-- name: FindConcept :one
SELECT * FROM debate_concept WHERE debate_id = sqlc.arg('debate_id') AND lower(name) = lower(sqlc.arg('name')::text);

-- name: CreateConcept :one
INSERT INTO debate_concept (id, debate_id, name, created_by) VALUES ($1, $2, $3, $4) RETURNING *;

-- name: DeleteConcept :exec
DELETE FROM debate_concept WHERE id = $1;

-- name: ListMeanings :many
-- The meanings given to the concepts of a debate, each with the current version of its statement.
SELECT m.concept_id, m.statement_id, m.created_by, h.id AS current_id
FROM concept_meaning m
JOIN statement h ON h.canonical_id = m.statement_id
WHERE m.debate_id = $1
  AND h.status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
ORDER BY m.created_at, m.statement_id;

-- name: AddMeaning :execrows
-- Any version of the statement stands for all of them.
INSERT INTO concept_meaning (concept_id, debate_id, statement_id, created_by)
SELECT sqlc.arg('concept_id'), sqlc.arg('debate_id'), s.canonical_id::uuid, sqlc.arg('created_by')
FROM statement s WHERE s.id = sqlc.arg('statement_id')
ON CONFLICT DO NOTHING;

-- name: RemoveMeaning :exec
DELETE FROM concept_meaning WHERE concept_id = $1 AND statement_id = $2;

-- name: ListConceptUses :many
SELECT * FROM concept_use WHERE debate_id = $1;

-- name: SetConceptUse :exec
INSERT INTO concept_use (concept_id, debate_id, statement_id, meaning_id, created_by) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (concept_id, statement_id) DO UPDATE SET meaning_id = EXCLUDED.meaning_id, created_by = EXCLUDED.created_by, created_at = now();

-- name: ClearConceptUse :exec
DELETE FROM concept_use WHERE concept_id = $1 AND statement_id = $2;
