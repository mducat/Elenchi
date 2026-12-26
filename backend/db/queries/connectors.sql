-- name: LinkConnector :one
-- None when its key is somebody else's, or was unlinked.
INSERT INTO llm_connector (id, user_id, name, key_hash) VALUES ($1, $2, $3, $4)
ON CONFLICT (key_hash) DO UPDATE SET name = EXCLUDED.name WHERE llm_connector.user_id = EXCLUDED.user_id AND llm_connector.revoked_at IS NULL
RETURNING *;

-- name: ListConnectors :many
-- Those that are open first. One that is open says so every few seconds.
SELECT sqlc.embed(c), COALESCE(c.last_seen_at > now() - interval '15 seconds', false)::bool AS open
FROM llm_connector c WHERE c.user_id = $1 AND c.revoked_at IS NULL
ORDER BY open DESC, c.created_at DESC;

-- name: UnlinkConnector :execrows
UPDATE llm_connector SET revoked_at = now() WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: UseConnector :one
-- The connector that a key is of, and who answers for it.
UPDATE llm_connector c SET last_seen_at = now() FROM app_user u
WHERE c.key_hash = $1 AND c.revoked_at IS NULL AND u.id = c.user_id
RETURNING sqlc.embed(c), sqlc.embed(u);

-- name: AskRun :exec
UPDATE llm_exchange SET connector_id = $2, run_state = 'ASKED', run_asked_at = now(), halted = NULL WHERE id = $1;

-- name: TakeRun :one
-- The next exchange that a connector is asked to run, which is then its own.
UPDATE llm_exchange SET run_state = 'RUNNING' WHERE id = (
  SELECT x.id FROM llm_exchange x WHERE x.connector_id = sqlc.arg('connector')::uuid AND x.run_state = 'ASKED' AND x.ended_at IS NULL
  ORDER BY x.run_asked_at LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: PauseRun :exec
-- A person has to speak before its agents do.
UPDATE llm_exchange SET run_state = 'WAITING' WHERE id = $1 AND run_state IN ('ASKED', 'RUNNING') AND ended_at IS NULL;

-- name: ResumeRun :exec
-- They did.
UPDATE llm_exchange SET run_state = 'ASKED', run_asked_at = now() WHERE id = $1 AND run_state = 'WAITING' AND ended_at IS NULL;

-- name: KeepRun :exec
-- They did so fast that its agents never left.
UPDATE llm_exchange SET run_state = 'RUNNING'
WHERE id = $1 AND connector_id = sqlc.arg('connector')::uuid AND run_state = 'ASKED' AND ended_at IS NULL;

-- name: HaltRun :exec
UPDATE llm_exchange SET run_state = 'HALTED', halted = sqlc.narg('reason')
WHERE id = $1 AND connector_id = sqlc.arg('connector')::uuid AND run_state = 'RUNNING' AND ended_at IS NULL;

-- name: HaltOtherRuns :exec
-- What a connector was running and is not any more, with what waits for it if it was closed meanwhile.
UPDATE llm_exchange SET run_state = 'HALTED', halted = NULL
WHERE connector_id = sqlc.arg('connector')::uuid AND ended_at IS NULL AND id IS DISTINCT FROM sqlc.narg('running')::uuid
  AND (run_state = 'RUNNING' OR run_state = 'ASKED' AND sqlc.arg('waiting')::bool);

-- name: EraseConnectorsByUser :exec
UPDATE llm_connector SET name = '', revoked_at = COALESCE(revoked_at, now()) WHERE user_id = $1;

-- name: EraseHaltsByUser :exec
UPDATE llm_exchange SET halted = NULL WHERE connector_id IN (SELECT c.id FROM llm_connector c WHERE c.user_id = $1);

-- name: GetLLMKey :one
SELECT * FROM llm_key WHERE id = $1;

-- name: LockOutConnector :exec
-- The secrets that a connector was given for exchanges that go on open nothing any more.
UPDATE llm_key SET key_hash = encode(sha256(gen_random_uuid()::text::bytea), 'hex')
WHERE id IN (SELECT x.key_id FROM llm_exchange x WHERE x.connector_id = sqlc.arg('connector')::uuid AND x.run_state IN ('ASKED', 'RUNNING', 'WAITING') AND x.ended_at IS NULL);

-- name: HaltPausedRuns :exec
-- Those that would come back to a connector once a person has spoken.
UPDATE llm_exchange SET run_state = 'HALTED' WHERE connector_id = sqlc.arg('connector')::uuid AND run_state = 'WAITING' AND ended_at IS NULL;
