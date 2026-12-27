-- name: CreateResolution :one
INSERT INTO debate_resolution (id, debate_id, exchange_id, key_id, sides, looks_up, held_side, holder_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: ListResolutions :many
-- Those of a debate, the latest first, with who asked and who speaks for a side.
SELECT sqlc.embed(r), k.model, u.id AS user_id, u.handle, u.deleted_at AS owner_deleted_at, h.handle AS holder, n.name AS connector,
       COALESCE(n.revoked_at IS NULL AND n.last_seen_at > now() - interval '15 seconds', false)::bool AS connector_open
FROM debate_resolution r JOIN llm_key k ON k.id = r.key_id JOIN app_user u ON u.id = k.user_id
  LEFT JOIN app_user h ON h.id = r.holder_id AND h.deleted_at IS NULL LEFT JOIN llm_connector n ON n.id = r.connector_id
WHERE r.debate_id = $1
ORDER BY r.created_at DESC, r.id;

-- name: ResolutionOfKey :one
SELECT * FROM debate_resolution WHERE key_id = $1;

-- name: ListResolutionSteps :many
SELECT * FROM resolution_step WHERE debate_id = $1 ORDER BY resolution_id, number;

-- name: AddResolutionStep :exec
INSERT INTO resolution_step (resolution_id, debate_id, number, kind, side, content, author_id) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: EndResolution :exec
UPDATE debate_resolution SET ended_at = clock_timestamp(), end_reason = $2 WHERE id = $1 AND ended_at IS NULL;

-- name: LeaveResolution :exec
-- An agent speaks for the side that a person held.
UPDATE debate_resolution SET held_side = NULL, holder_id = NULL WHERE id = $1;

-- name: AskResolution :exec
UPDATE debate_resolution SET connector_id = $2, run_state = 'ASKED', run_asked_at = now(), halted = NULL WHERE id = $1;

-- name: PauseResolution :exec
-- A person has to speak before its agents do.
UPDATE debate_resolution SET run_state = 'WAITING' WHERE id = $1 AND run_state IN ('ASKED', 'RUNNING') AND ended_at IS NULL;

-- name: ResumeResolution :exec
UPDATE debate_resolution SET run_state = 'ASKED', run_asked_at = now() WHERE id = $1 AND run_state = 'WAITING' AND ended_at IS NULL;

-- name: TakeResolution :one
-- The next one that a connector is asked to run, which is then its own.
UPDATE debate_resolution SET run_state = 'RUNNING' WHERE id = (
  SELECT r.id FROM debate_resolution r WHERE r.connector_id = sqlc.arg('connector')::uuid AND r.run_state = 'ASKED' AND r.ended_at IS NULL
  ORDER BY r.run_asked_at LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: StopResolutionsByUser :exec
UPDATE debate_resolution SET ended_at = clock_timestamp(), end_reason = 'STOPPED'
WHERE ended_at IS NULL AND key_id IN (SELECT k.id FROM llm_key k WHERE k.user_id = $1);

-- name: EraseResolutionStepsByAuthor :exec
UPDATE resolution_step SET content = NULL WHERE author_id = sqlc.arg('author')::uuid;

-- name: LeaveResolutionsByUser :many
-- Gives the debates of those in progress, which may have waited for them.
UPDATE debate_resolution SET held_side = NULL, holder_id = NULL WHERE holder_id = sqlc.arg('holder')::uuid AND ended_at IS NULL RETURNING debate_id;
