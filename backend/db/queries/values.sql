-- name: ListValues :many
SELECT * FROM value ORDER BY name;

-- name: CreateValueProfile :one
INSERT INTO value_profile (id, name, context, priorities, owner_id, is_public)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetValueProfile :one
SELECT * FROM value_profile WHERE id = $1;

-- name: ListVisibleValueProfiles :many
SELECT * FROM value_profile WHERE is_public OR owner_id = $1 ORDER BY created_at;

-- name: SetInferenceValue :exec
INSERT INTO inference_value (inference_id, value_id, confirmed_by) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: ListDebateInferenceValues :many
SELECT iv.* FROM inference_value iv
JOIN inference i ON i.id = iv.inference_id
WHERE i.debate_id = $1;
