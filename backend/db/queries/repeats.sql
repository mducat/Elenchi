-- name: ListDebateRepeats :many
-- What was said of claims of a debate repeating others, oldest first, by the first version of each.
-- A decision is outdated when a claim was reworded since.
SELECT r.id, r.from_id, r.to_id, r.review_status, r.created_by, f.canonical_id::uuid AS from_claim, t.canonical_id::uuid AS to_claim,
       COALESCE(r.decided_by, r.created_by) AS decided_by, u.handle AS decided_by_handle, COALESCE(r.decided_at, r.created_at)::timestamptz AS decided_at,
       (r.review_status IN ('VALIDATED', 'REJECTED') AND EXISTS (
         SELECT 1 FROM statement v JOIN statement old ON old.id = v.supersedes
         WHERE v.canonical_id IN (f.canonical_id, t.canonical_id) AND v.text <> old.text AND v.created_at > COALESCE(r.decided_at, r.created_at)))::bool AS outdated
FROM statement_relation r
JOIN statement f ON f.id = r.from_id
JOIN statement t ON t.id = r.to_id
LEFT JOIN app_user u ON u.id = COALESCE(r.decided_by, r.created_by)
WHERE r.kind = 'DUPLICATE_OF' AND EXISTS (SELECT 1 FROM debate_statement ds WHERE ds.debate_id = $1 AND ds.statement_id IN (r.from_id, r.to_id))
ORDER BY r.created_at, r.id;

-- name: CreateRepeat :one
INSERT INTO statement_relation (id, kind, from_id, to_id, review_status, evidence, created_by, decided_by, decided_at)
VALUES (sqlc.arg('id'), 'DUPLICATE_OF', sqlc.arg('from_id'), sqlc.arg('to_id'), sqlc.arg('review_status'), sqlc.arg('evidence'), sqlc.arg('created_by'),
        sqlc.narg('decided_by'), CASE WHEN sqlc.narg('decided_by')::uuid IS NOT NULL THEN now() END)
RETURNING *;

-- name: DecideRepeat :exec
-- Also between which claims: others were confirmed the same meanwhile.
UPDATE statement_relation
SET review_status = sqlc.arg('review_status'), from_id = sqlc.arg('from_id'), to_id = sqlc.arg('to_id'), decided_by = sqlc.arg('decided_by'), decided_at = now()
WHERE id = sqlc.arg('id');

-- name: ListArguedPairs :many
-- The claims of a debate given as a reason for or against another, by the first version of each.
SELECT DISTINCT p.canonical_id::uuid AS one, c.canonical_id::uuid AS other
FROM inference i
JOIN inference_premise ip ON ip.inference_id = i.id
JOIN statement p ON p.id = ip.statement_id
JOIN statement c ON c.id = i.conclusion_id
WHERE i.debate_id = sqlc.arg('debate_id')::uuid AND i.review_status NOT IN ('REJECTED', 'RETRACTED')
UNION
SELECT s.canonical_id::uuid, t.canonical_id::uuid
FROM conflict k
JOIN statement s ON s.id = k.source_statement_id
JOIN statement t ON t.id = k.target_statement_id
WHERE k.debate_id = sqlc.arg('debate_id')::uuid AND k.review_status NOT IN ('REJECTED', 'RETRACTED');
