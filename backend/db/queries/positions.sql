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

-- name: ShowClaimSet :exec
UPDATE claim_set SET shown_at = CASE WHEN sqlc.arg('shown')::bool THEN COALESCE(shown_at, now()) END WHERE id = sqlc.arg('id');

-- name: ListShownClaimSets :many
-- The latest that people who can read the debate chose to show there, except those that moderation
-- hides. One row for each claim that its author still accepts: as it is now, and as they accepted it.
SELECT c.id, c.name, c.user_id, u.handle, c.shown_at, h.id AS claim_id, h.text, w.text AS accepted_text
FROM (
  SELECT x.* FROM claim_set x JOIN debate d ON d.id = x.debate_id
  WHERE x.debate_id = sqlc.arg('debate_id') AND x.shown_at IS NOT NULL
    AND (d.visibility = 'PUBLIC' OR EXISTS (SELECT 1 FROM group_member g WHERE g.group_id = d.group_id AND g.user_id = x.user_id))
    AND NOT EXISTS (SELECT 1 FROM moderation_hidden m WHERE m.target_type = 'claim_set' AND m.target_id = x.id)
  ORDER BY x.shown_at DESC, x.id LIMIT sqlc.arg('max_results')
) c
JOIN app_user u ON u.id = c.user_id
JOIN claim_set_member m ON m.set_id = c.id
JOIN statement h ON h.canonical_id = m.statement_id AND h.status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
JOIN LATERAL (
  SELECT max(a.accepted_at) AS at FROM acceptance a
  WHERE a.user_id = c.user_id
    AND (a.statement_id = m.statement_id
         OR a.inference_id IN (
           SELECT i.id FROM inference i JOIN statement s ON s.id = i.conclusion_id WHERE s.canonical_id = m.statement_id
           UNION ALL SELECT p.inference_id FROM inference_premise p JOIN statement s ON s.id = p.statement_id WHERE s.canonical_id = m.statement_id))
) a ON a.at IS NOT NULL
JOIN statement w ON w.id = (SELECT v.id FROM statement v WHERE v.canonical_id = m.statement_id AND v.created_at <= a.at ORDER BY v.version DESC LIMIT 1)
ORDER BY c.shown_at DESC, c.id, h.created_at, h.id;

-- name: GetShownClaimSet :one
SELECT * FROM claim_set WHERE id = $1 AND shown_at IS NOT NULL;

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
SELECT c.id, c.debate_id, c.name, c.shown_at, c.created_at, h.id AS claim_id, h.canonical_id::uuid AS canonical_id, h.text
FROM claim_set c
JOIN claim_set_member m ON m.set_id = c.id
JOIN statement h ON h.canonical_id = m.statement_id AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
WHERE c.user_id = $1
ORDER BY c.created_at, c.id, h.created_at, h.id;

-- name: DeleteClaimSetsByUser :exec
DELETE FROM claim_set WHERE user_id = $1;

-- name: DeleteReconciliationsByUser :exec
DELETE FROM reconciliation WHERE user_id = $1;
