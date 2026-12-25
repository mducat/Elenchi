-- name: CreateExchange :one
INSERT INTO llm_exchange (id, debate_id, key_id, statement_id, max_turns) VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: ListExchanges :many
-- Those of a debate, the latest first, with who answers for them.
SELECT sqlc.embed(x), k.model, u.id AS user_id, u.handle, u.deleted_at AS owner_deleted_at
FROM llm_exchange x JOIN llm_key k ON k.id = x.key_id JOIN app_user u ON u.id = k.user_id
WHERE x.debate_id = $1
ORDER BY x.created_at DESC, x.id;

-- name: ListDebateTurns :many
SELECT * FROM llm_turn WHERE debate_id = $1 ORDER BY exchange_id, number;

-- name: ExchangeOfKey :one
SELECT * FROM llm_exchange WHERE key_id = $1;

-- name: SetExchangeAnswer :exec
UPDATE llm_exchange SET statement_id = $2 WHERE id = $1;

-- name: AddTurn :exec
INSERT INTO llm_turn (exchange_id, debate_id, number, role, written, note, defining, directions, granted) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: CountWrittenSinceTurn :one
-- What the agent whose turn it is has published.
SELECT count(*) FROM llm_proposal p
WHERE p.key_id = $1 AND p.created_at > COALESCE((SELECT max(t.created_at) FROM llm_turn t WHERE t.exchange_id = $2), '-infinity');

-- name: CountWrittenAs :one
-- How many of some claims were published with a key in a given role.
SELECT count(DISTINCT statement_id) FROM llm_proposal WHERE key_id = $1 AND role = $2 AND statement_id = ANY(sqlc.arg(claims)::uuid[]);

-- name: EndExchange :execrows
UPDATE llm_exchange SET ended_at = now(), end_reason = $2 WHERE id = $1 AND ended_at IS NULL;

-- name: StopDebateExchanges :exec
UPDATE llm_exchange SET ended_at = now(), end_reason = 'STOPPED' WHERE debate_id = $1 AND ended_at IS NULL;

-- name: StopExchangesByUser :exec
UPDATE llm_exchange SET ended_at = now(), end_reason = 'STOPPED'
WHERE ended_at IS NULL AND key_id IN (SELECT k.id FROM llm_key k WHERE k.user_id = $1);
