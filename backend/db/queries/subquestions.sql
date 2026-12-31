-- name: SetDebateParent :one
UPDATE debate SET parent_id = $2, parent_camps = $3 WHERE id = $1 RETURNING *;

-- name: ListSubDebates :many
SELECT * FROM debate WHERE parent_id = $1 AND deleted_at IS NULL ORDER BY created_at, id;

-- name: CountSubQuestions :exec
-- What these debates came to is taken up in the one that they come from.
UPDATE debate SET counted_at = clock_timestamp() WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ListSubQuestions :many
-- All that were proposed in a debate, opened, dismissed or waiting.
SELECT * FROM sub_question WHERE debate_id = $1 ORDER BY created_at, id;

-- name: ProposeSubQuestion :exec
INSERT INTO sub_question (id, debate_id, question, why) VALUES ($1, $2, $3, $4);

-- name: OpenedByModerator :exec
INSERT INTO sub_question (id, debate_id, question, why, opened_as, exchange_id) VALUES ($1, $2, $3, $4, $5, $6);

-- name: AsideOf :one
-- The sub-question that the exchange in progress in a debate waits for, with its own exchange.
SELECT d.id AS debate_id, d.question, x.id AS exchange_id, x.key_id, x.max_turns, (SELECT count(*) FROM llm_turn t WHERE t.exchange_id = x.id) AS turns
FROM sub_question q JOIN debate d ON d.id = q.opened_as JOIN llm_exchange x ON x.id = q.exchange_id
WHERE q.debate_id = $1 AND x.ended_at IS NULL;

-- name: WaitsFor :one
-- Whether the exchange in progress in another debate waits for this one, and runs it.
SELECT EXISTS (SELECT 1 FROM sub_question q JOIN llm_exchange m ON m.debate_id = q.debate_id AND m.ended_at IS NULL WHERE q.exchange_id = sqlc.arg(id)::uuid);

-- name: DismissSubQuestion :execrows
UPDATE sub_question SET dismissed_at = now() WHERE id = $1 AND debate_id = $2 AND dismissed_at IS NULL AND opened_as IS NULL;

-- name: OpenSubQuestion :execrows
UPDATE sub_question SET opened_as = $3 WHERE id = $1 AND debate_id = $2 AND dismissed_at IS NULL AND opened_as IS NULL;

-- name: UpdateExchangeSummary :exec
-- An exchange that was over goes on for its last words and another summary.
UPDATE llm_exchange SET max_turns = $2, updates_after = $3, kept_turn = NULL, kept_by = NULL, ended_at = NULL, end_reason = NULL, closed_by = NULL,
  connector_id = NULL, run_state = NULL -- somebody has to run it again
WHERE id = $1;
