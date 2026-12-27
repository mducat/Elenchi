-- name: CreateInference :one
INSERT INTO inference (id, debate_id, scheme, scheme_version, qualifier, warrant_id, conclusion_id,
                       created_by, assistant_trace, review_status, reviewed_by, contribution_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: AddPremise :exec
INSERT INTO inference_premise (inference_id, statement_id, premise_role, ordinal)
VALUES ($1, $2, $3, $4);

-- name: DropAssumption :exec
-- The claim stays in the debate, and who wrote it in llm_proposal. It is named by any version of its statement.
DELETE FROM inference_premise p USING statement s, statement named
WHERE p.inference_id = sqlc.arg('inference_id') AND p.premise_role = 'ASSUMPTION' AND s.id = p.statement_id
  AND named.id = sqlc.arg('statement_id') AND named.canonical_id = s.canonical_id;

-- name: SetPremiseScheme :execrows
-- The premise is named by any version of its statement. Null: the scheme of its argument.
UPDATE inference_premise p SET scheme = sqlc.narg('scheme')
FROM statement s, statement named
WHERE p.inference_id = sqlc.arg('inference_id') AND s.id = p.statement_id
  AND named.id = sqlc.arg('statement_id') AND named.canonical_id = s.canonical_id;

-- name: GetInference :one
SELECT * FROM inference WHERE id = $1;

-- name: LockInference :one
SELECT * FROM inference WHERE id = $1 FOR UPDATE;

-- name: SettleInference :one
-- Where an argument stands, once put back or reviewed: the last decision on it, unless its author answered it.
UPDATE inference i SET withdrawn_at = NULL, review_status = COALESCE(r.decision, 'PROPOSED'::review_status), reviewed_by = r.reviewer_id
FROM (SELECT sqlc.arg('id')::uuid AS id) x
LEFT JOIN LATERAL (SELECT * FROM review WHERE inference_id = x.id ORDER BY created_at DESC LIMIT 1) r ON r.reply IS NULL
WHERE i.id = x.id
RETURNING i.*;

-- name: WithdrawInference :exec
UPDATE inference SET review_status = 'RETRACTED', reviewed_by = NULL, withdrawn_at = now() WHERE id = $1;

-- name: ListDebateInferences :many
SELECT * FROM inference WHERE debate_id = $1 ORDER BY created_at, id LIMIT $2;

-- name: ListDebatePremises :many
SELECT p.* FROM inference_premise p
JOIN inference i ON i.id = p.inference_id
WHERE i.debate_id = $1
ORDER BY p.inference_id, p.ordinal;
