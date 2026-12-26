-- name: SetDebateParent :one
UPDATE debate SET parent_id = $2, parent_camps = $3 WHERE id = $1 RETURNING *;

-- name: ListSubDebates :many
SELECT * FROM debate WHERE parent_id = $1 ORDER BY created_at, id;

-- name: CountSubQuestions :exec
-- What these debates came to is taken up in the one that they come from.
UPDATE debate SET counted_at = clock_timestamp() WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ListSubQuestions :many
-- All that were proposed in a debate, opened, dismissed or waiting.
SELECT * FROM sub_question WHERE debate_id = $1 ORDER BY created_at, id;

-- name: ProposeSubQuestion :exec
INSERT INTO sub_question (id, debate_id, question, why) VALUES ($1, $2, $3, $4);

-- name: DismissSubQuestion :execrows
UPDATE sub_question SET dismissed_at = now() WHERE id = $1 AND debate_id = $2 AND dismissed_at IS NULL AND opened_as IS NULL;

-- name: OpenSubQuestion :execrows
UPDATE sub_question SET opened_as = $3 WHERE id = $1 AND debate_id = $2 AND dismissed_at IS NULL AND opened_as IS NULL;

-- name: UpdateExchangeSummary :exec
-- An exchange that was over goes on for its last words and another summary.
UPDATE llm_exchange SET max_turns = $2, updates_after = $3, kept_turn = NULL, kept_by = NULL, ended_at = NULL, end_reason = NULL, closed_by = NULL,
  connector_id = NULL, run_state = NULL -- somebody has to run it again
WHERE id = $1;
