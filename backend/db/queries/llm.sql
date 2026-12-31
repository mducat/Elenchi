-- name: CreateLLMKey :one
INSERT INTO llm_key (id, user_id, model, key_hash) VALUES ($1, $2, $3, $4) RETURNING *;

-- name: ListLLMKeys :many
-- Without those made for an exchange, a comparison or a resolution, which are of no use outside it.
SELECT * FROM llm_key k WHERE user_id = $1 AND revoked_at IS NULL AND NOT EXISTS (SELECT 1 FROM llm_exchange x WHERE x.key_id = k.id)
  AND NOT EXISTS (SELECT 1 FROM debate_comparison c WHERE c.key_id = k.id) AND NOT EXISTS (SELECT 1 FROM debate_resolution r WHERE r.key_id = k.id)
ORDER BY created_at;

-- name: RevokeLLMKey :execrows
UPDATE llm_key SET revoked_at = now() WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: RenewLLMKey :exec
-- The former secret opens nothing any more.
UPDATE llm_key SET key_hash = $2 WHERE id = $1;

-- name: UseLLMKey :one
-- The key and who answers for it. One made for a comparison or a resolution opens little else.
UPDATE llm_key k SET last_used_at = now() FROM app_user u
WHERE k.key_hash = $1 AND k.revoked_at IS NULL AND u.id = k.user_id
RETURNING sqlc.embed(k), sqlc.embed(u), EXISTS (SELECT 1 FROM debate_comparison c WHERE c.key_id = k.id)::bool AS compares,
  EXISTS (SELECT 1 FROM debate_resolution r WHERE r.key_id = k.id)::bool AS resolves;

-- name: ListLLMDebates :many
-- The debates that models may complete: public, not concluded, and not closed to them.
SELECT * FROM debate
WHERE visibility = 'PUBLIC' AND concluded_at IS NULL AND archived_at IS NULL AND settings->'llm_gaps' IS DISTINCT FROM '[]'::jsonb
  AND settings->>'participants' IS DISTINCT FROM 'PEOPLE'
  AND (sqlc.narg('before')::timestamptz IS NULL OR created_at < sqlc.narg('before'))
ORDER BY created_at DESC
LIMIT $1;

-- name: CreateLLMProposal :one
INSERT INTO llm_proposal (id, debate_id, key_id, gap, target_id, text, note, concept, role, camp, author_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: ListLLMProposals :many
SELECT sqlc.embed(p), k.model, u.handle, u.deleted_at AS owner_deleted_at,
       EXISTS (SELECT 1 FROM llm_proposal_refusal r WHERE r.proposal_id = p.id)::bool AS refused,
       EXISTS (SELECT 1 FROM llm_proposal_refusal r WHERE r.proposal_id = p.id AND r.user_id = sqlc.narg('viewer'))::bool AS refused_by_viewer
FROM llm_proposal p JOIN llm_key k ON k.id = p.key_id JOIN app_user u ON u.id = k.user_id
WHERE p.debate_id = sqlc.arg('debate_id')
ORDER BY p.created_at, p.id;

-- name: LockLLMProposal :one
SELECT * FROM llm_proposal WHERE id = $1 AND debate_id = $2 FOR UPDATE;

-- name: AcceptLLMProposal :exec
UPDATE llm_proposal SET accepted_by = $2, accepted_at = now(), statement_id = $3 WHERE id = $1;

-- name: RefuseLLMProposal :exec
INSERT INTO llm_proposal_refusal (proposal_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: ListLLMClaims :many
-- The claims that a model wrote, or a person who took its place in an exchange, by the first version of each. One that somebody had already made
-- when its proposal was added is not among them.
SELECT DISTINCT ON (s.id) s.id AS canonical_id, k.model, p.role, p.camp, (p.author_id IS NOT NULL)::bool AS person
FROM llm_proposal p JOIN llm_key k ON k.id = p.key_id JOIN statement s ON s.id = p.statement_id
WHERE s.canonical_id = ANY(sqlc.arg('claims')::uuid[]) AND s.created_at >= p.accepted_at
ORDER BY s.id, p.accepted_at;

-- name: ListClaimDates :many
-- When claims were first written, by their first version.
SELECT id, created_at FROM statement WHERE id = ANY(sqlc.arg('claims')::uuid[]);

-- name: DeleteLLMProposalsByUser :exec
-- What their models proposed and nobody added.
DELETE FROM llm_proposal WHERE statement_id IS NULL AND key_id IN (SELECT k.id FROM llm_key k WHERE k.user_id = $1);

-- name: DeleteLLMRefusalsByUser :exec
DELETE FROM llm_proposal_refusal WHERE user_id = $1;

-- name: EraseLLMKeysByUser :exec
UPDATE llm_key SET model = '', revoked_at = COALESCE(revoked_at, now()) WHERE user_id = $1;
