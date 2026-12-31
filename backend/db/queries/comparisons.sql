-- name: CreateComparison :one
INSERT INTO debate_comparison (id, first_id, second_id, key_id) VALUES ($1, $2, $3, $4) RETURNING *;

-- name: ListComparisons :many
-- Those of two debates, the latest first, with who asked.
SELECT sqlc.embed(c), k.model, k.user_id, n.name AS connector,
       COALESCE(n.revoked_at IS NULL AND n.last_seen_at > now() - interval '15 seconds', false)::bool AS connector_open
FROM debate_comparison c JOIN llm_key k ON k.id = c.key_id LEFT JOIN llm_connector n ON n.id = c.connector_id
WHERE c.first_id = $1 AND c.second_id = $2
ORDER BY c.created_at DESC, c.id;

-- name: GetComparison :one
SELECT sqlc.embed(c), k.user_id, COALESCE(n.revoked_at IS NULL AND n.last_seen_at > now() - interval '15 seconds', false)::bool AS connector_open
FROM debate_comparison c JOIN llm_key k ON k.id = c.key_id LEFT JOIN llm_connector n ON n.id = c.connector_id
WHERE c.id = $1 FOR UPDATE OF c;

-- name: ComparisonOfKey :one
SELECT * FROM debate_comparison WHERE key_id = $1;

-- name: EndComparison :execrows
UPDATE debate_comparison SET ended_at = clock_timestamp(), end_reason = $2 WHERE id = $1 AND ended_at IS NULL;

-- name: StopComparisonsByUser :exec
UPDATE debate_comparison SET ended_at = clock_timestamp(), end_reason = 'STOPPED'
WHERE ended_at IS NULL AND key_id IN (SELECT k.id FROM llm_key k WHERE k.user_id = $1);

-- name: AddMatch :exec
INSERT INTO comparison_match (comparison_id, number, kind, name, in_first, in_second, relation, note) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListMatches :many
SELECT * FROM comparison_match WHERE comparison_id = $1 ORDER BY number;

-- name: JudgeMatch :execrows
UPDATE comparison_match SET judged = sqlc.narg('same') WHERE comparison_id = $1 AND number = $2 AND relation IS NOT NULL;

-- name: AskComparison :exec
UPDATE debate_comparison SET connector_id = $2, run_state = 'ASKED', run_asked_at = now(), halted = NULL WHERE id = $1;

-- name: TakeComparison :one
-- The next comparison that a connector is asked to run, which is then its own.
UPDATE debate_comparison SET run_state = 'RUNNING' WHERE id = (
  SELECT c.id FROM debate_comparison c WHERE c.connector_id = sqlc.arg('connector')::uuid AND c.run_state = 'ASKED' AND c.ended_at IS NULL
  ORDER BY c.run_asked_at LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: ListComparable :many
-- The public debates whose latest exchange between agents is over, but for one of them, those whose question is the closest first.
SELECT d.id, d.title, d.question, d.created_at, similarity(lower(d.question), lower(sqlc.arg('question')::text))::float8 AS likeness,
       EXISTS (SELECT 1 FROM debate_comparison c WHERE c.end_reason = 'DONE'
               AND c.first_id IN (d.id, sqlc.arg('id')::uuid) AND c.second_id IN (d.id, sqlc.arg('id')::uuid))::bool AS compared
FROM debate d
WHERE d.visibility = 'PUBLIC' AND d.archived_at IS NULL AND d.id <> sqlc.arg('id')::uuid
  AND (SELECT x.end_reason FROM llm_exchange x WHERE x.debate_id = d.id ORDER BY x.created_at DESC, x.id LIMIT 1) IN ('DONE', 'LIMIT')
ORDER BY likeness DESC, d.created_at DESC
LIMIT 50;
