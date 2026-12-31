-- name: AcceptClaim :exec
-- Accepting it again is accepting it as it is worded now.
INSERT INTO acceptance (user_id, statement_id) VALUES (sqlc.arg('user_id'), sqlc.arg('canonical_id')::uuid)
ON CONFLICT (user_id, statement_id) DO UPDATE SET accepted_at = now();

-- name: AcceptArgument :exec
INSERT INTO acceptance (user_id, inference_id) VALUES (sqlc.arg('user_id'), sqlc.arg('inference_id')::uuid)
ON CONFLICT (user_id, inference_id) DO UPDATE SET accepted_at = now();

-- name: UnacceptClaim :exec
-- And the arguments it has a part in, which cannot be accepted without it.
WITH said AS (
  SELECT v.id FROM statement s JOIN statement v ON v.canonical_id = s.canonical_id WHERE s.id = sqlc.arg('statement_id')
)
DELETE FROM acceptance a
WHERE a.user_id = sqlc.arg('user_id')
  AND (a.statement_id IN (SELECT id FROM said)
       OR EXISTS (SELECT 1 FROM inference i WHERE i.id = a.inference_id AND i.conclusion_id IN (SELECT id FROM said))
       OR EXISTS (SELECT 1 FROM inference_premise p WHERE p.inference_id = a.inference_id AND p.statement_id IN (SELECT id FROM said)));

-- name: UnacceptArgument :exec
DELETE FROM acceptance WHERE user_id = sqlc.arg('user_id') AND inference_id = sqlc.arg('inference_id')::uuid;

-- name: DeleteAcceptancesByUser :exec
DELETE FROM acceptance WHERE user_id = $1;

-- name: ListAcceptedClaims :many
-- Once for each debate it is in, as it is now and as it was when accepted.
SELECT d.id AS debate_id, d.title AS debate_title, a.accepted_at,
       h.id, h.canonical_id::uuid AS canonical_id, h.text, h.status, w.id AS former_id, w.text AS former_text
FROM acceptance a
JOIN statement h ON h.canonical_id = a.statement_id AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
JOIN statement w ON w.id = (SELECT v.id FROM statement v WHERE v.canonical_id = a.statement_id AND v.created_at <= a.accepted_at ORDER BY v.version DESC LIMIT 1)
JOIN debate d ON d.id IN (SELECT statement_debates(a.statement_id)) AND d.deleted_at IS NULL
WHERE a.user_id = $1
ORDER BY a.accepted_at DESC, a.statement_id;

-- name: ListAcceptedArguments :many
-- One row for each claim of an argument: its reasons in order, then what they support.
SELECT d.id AS debate_id, d.title AS debate_title, a.accepted_at, i.id AS inference_id, i.scheme, i.review_status,
       c.concludes, c.own_scheme,
       h.id, h.canonical_id::uuid AS canonical_id, h.text, h.status, w.id AS former_id, w.text AS former_text
FROM acceptance a
JOIN inference i ON i.id = a.inference_id
JOIN debate d ON d.id = i.debate_id AND d.deleted_at IS NULL
JOIN LATERAL (
  SELECT p.statement_id, p.ordinal, false AS concludes, COALESCE(p.scheme, '')::text AS own_scheme FROM inference_premise p WHERE p.inference_id = i.id
  UNION ALL SELECT i.conclusion_id, 0, true, ''
) c ON true
JOIN statement s ON s.id = c.statement_id
JOIN statement h ON h.canonical_id = s.canonical_id AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
JOIN statement w ON w.id = (SELECT v.id FROM statement v WHERE v.canonical_id = s.canonical_id AND v.created_at <= a.accepted_at ORDER BY v.version DESC LIMIT 1)
WHERE a.user_id = $1
ORDER BY a.accepted_at DESC, i.id, c.concludes, c.ordinal;

-- name: ArgumentWithdrawn :one
SELECT argument_withdrawn($1::uuid)::bool;
