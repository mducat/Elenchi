-- name: Reconcile :exec
INSERT INTO reconciliation (user_id, conflict_id) VALUES ($1, $2)
ON CONFLICT (user_id, conflict_id) DO UPDATE SET created_at = now();

-- name: Unreconcile :exec
DELETE FROM reconciliation WHERE user_id = $1 AND conflict_id = $2;

-- name: ListReconciled :many
-- Those of a debate whose claims were not changed since: other words are to be looked at again.
SELECT r.conflict_id FROM reconciliation r
JOIN conflict k ON k.id = r.conflict_id
LEFT JOIN inference i ON i.id = k.source_inference_id
LEFT JOIN inference j ON j.id = k.target_inference_id
WHERE r.user_id = sqlc.arg('user_id') AND k.debate_id = sqlc.arg('debate_id')
  AND NOT EXISTS (
    SELECT 1 FROM statement s JOIN statement v ON v.canonical_id = s.canonical_id
    WHERE v.created_at > r.created_at
      AND (s.id IN (k.source_statement_id, k.target_statement_id, i.conclusion_id, j.conclusion_id)
           OR EXISTS (SELECT 1 FROM inference_premise p WHERE p.inference_id = j.id AND p.statement_id = s.id)));

-- name: CreateClaimSet :exec
INSERT INTO claim_set (id, user_id, debate_id, name) VALUES ($1, $2, $3, $4);

-- name: LockClaimSet :one
SELECT * FROM claim_set WHERE id = $1 AND user_id = $2 FOR UPDATE;

-- name: RenameClaimSet :exec
UPDATE claim_set SET name = $2 WHERE id = $1;

-- name: ClearClaimSet :exec
DELETE FROM claim_set_member WHERE set_id = $1;

-- name: FillClaimSet :execrows
-- With claims of its debate, given by any version.
INSERT INTO claim_set_member (set_id, statement_id)
SELECT DISTINCT c.id, s.canonical_id::uuid
FROM claim_set c, statement s
WHERE c.id = sqlc.arg('set_id') AND s.id = ANY(sqlc.arg('claims')::uuid[])
  AND c.debate_id IN (SELECT statement_debates(s.id));

-- name: DeleteClaimSet :execrows
DELETE FROM claim_set WHERE id = $1 AND user_id = $2;

-- name: ListClaimSets :many
-- One row for each claim of a set, as it is worded now.
SELECT c.id, c.debate_id, c.name, c.created_at, h.id AS claim_id, h.canonical_id::uuid AS canonical_id, h.text
FROM claim_set c
JOIN claim_set_member m ON m.set_id = c.id
JOIN statement h ON h.canonical_id = m.statement_id AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
WHERE c.user_id = $1
ORDER BY c.created_at, c.id, h.created_at, h.id;

-- name: DeleteClaimSetsByUser :exec
DELETE FROM claim_set WHERE user_id = $1;

-- name: DeleteReconciliationsByUser :exec
DELETE FROM reconciliation WHERE user_id = $1;
