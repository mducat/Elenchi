-- name: CreateInference :one
INSERT INTO inference (id, debate_id, scheme, scheme_version, qualifier, warrant_id, conclusion_id,
                       created_by, assistant_trace, review_status, reviewed_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: AddPremise :exec
INSERT INTO inference_premise (inference_id, statement_id, premise_role, ordinal)
VALUES ($1, $2, $3, $4);

-- name: GetInference :one
SELECT * FROM inference WHERE id = $1;

-- name: ReviewInference :one
UPDATE inference SET review_status = $2, reviewed_by = $3
WHERE id = $1 AND review_status = 'PROPOSED'
RETURNING *;

-- name: ListDebateInferences :many
SELECT * FROM inference WHERE debate_id = $1 ORDER BY created_at LIMIT $2;

-- name: ListDebatePremises :many
SELECT p.* FROM inference_premise p
JOIN inference i ON i.id = p.inference_id
WHERE i.debate_id = $1
ORDER BY p.inference_id, p.ordinal;
