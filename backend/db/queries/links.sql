-- name: LinkClaims :exec
INSERT INTO claim_link (a, b, created_by)
VALUES (LEAST(sqlc.arg('claim')::uuid, sqlc.arg('other')::uuid), GREATEST(sqlc.arg('claim')::uuid, sqlc.arg('other')::uuid), sqlc.arg('created_by'))
ON CONFLICT DO NOTHING;

-- name: GetClaimLink :one
SELECT * FROM claim_link
WHERE a = LEAST(sqlc.arg('claim')::uuid, sqlc.arg('other')::uuid) AND b = GREATEST(sqlc.arg('claim')::uuid, sqlc.arg('other')::uuid);

-- name: UnlinkClaims :exec
DELETE FROM claim_link
WHERE a = LEAST(sqlc.arg('claim')::uuid, sqlc.arg('other')::uuid) AND b = GREATEST(sqlc.arg('claim')::uuid, sqlc.arg('other')::uuid);

-- name: ListClaimsElsewhere :many
-- The claims of a debate that other debates the viewer can see have too: the same one, one that
-- was confirmed to repeat it, or one that somebody linked to it. Concluded debates come first.
WITH here AS (
  SELECT s.canonical_id AS claim, s.id AS statement_id
  FROM debate_statement ds JOIN statement s ON s.id = ds.statement_id
  WHERE ds.debate_id = sqlc.arg('debate_id')::uuid AND s.status <> 'RETRACTED'
    AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
), pairs AS (
  SELECT claim, statement_id, claim AS other FROM here
  UNION
  SELECT h.claim, h.statement_id, CASE WHEN l.a = h.claim THEN l.b ELSE l.a END
  FROM here h JOIN claim_link l ON h.claim IN (l.a, l.b)
  UNION
  SELECT h.claim, h.statement_id, o.canonical_id
  FROM here h
  JOIN statement v ON v.canonical_id = h.claim
  JOIN statement_relation r ON v.id IN (r.from_id, r.to_id) AND r.kind = 'DUPLICATE_OF' AND r.review_status = 'VALIDATED'
  JOIN statement o ON o.id = CASE WHEN r.from_id = v.id THEN r.to_id ELSE r.from_id END
)
SELECT p.claim::uuid AS claim, p.statement_id::uuid AS statement_id, s.canonical_id AS other_claim, s.id AS other_id, s.text,
       d.id AS debate_id, d.title, d.question, d.concluded_at, l.created_by AS linked_by
FROM pairs p
JOIN statement s ON s.canonical_id = p.other AND s.status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
JOIN debate_statement ds ON ds.statement_id = s.id AND ds.debate_id <> sqlc.arg('debate_id')::uuid
JOIN debate d ON d.id = ds.debate_id
LEFT JOIN claim_link l ON l.a = LEAST(p.claim, p.other) AND l.b = GREATEST(p.claim, p.other)
WHERE (d.visibility = 'PUBLIC'
       OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
ORDER BY d.concluded_at DESC NULLS LAST, d.created_at DESC, d.id, s.created_at, s.id
LIMIT sqlc.arg('max_results');

-- name: ListAskedQuestions :many
-- The latest questions that the viewer can see debated, with the answers listed there, and how
-- much each looks like the one given.
SELECT d.id, d.title, d.question, d.language, d.concluded_at, similarity(d.question, sqlc.arg('question')::text)::float8 AS score,
       COALESCE((SELECT array_agg(s.text ORDER BY a.position) FROM debate_answer a
                 JOIN statement s ON s.canonical_id = a.statement_id AND s.status <> 'RETRACTED'
                   AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
                   AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
                 WHERE a.debate_id = d.id), '{}')::text[] AS answers
FROM debate d
WHERE d.archived_at IS NULL AND (d.visibility = 'PUBLIC'
   OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
ORDER BY d.created_at DESC
LIMIT sqlc.arg('max_results');
