-- name: ListFactChecks :many
SELECT c.*, s.text AS said FROM fact_check c JOIN statement s ON s.id = c.checked_as WHERE c.debate_id = $1 ORDER BY c.created_at, c.id;

-- name: ListFactCheckAnswers :many
SELECT sqlc.embed(a), u.handle, u.deleted_at AS author_deleted_at
FROM fact_check_answer a LEFT JOIN app_user u ON u.id = a.user_id
WHERE a.debate_id = $1 ORDER BY a.created_at, a.id;

-- name: AddFactCheck :exec
INSERT INTO fact_check (id, debate_id, exchange_id, statement_id, checked_as, turn, fact, verdict, finding, source_url, source_title)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: SetCheckedBefore :execrows
UPDATE llm_exchange SET checked_before = $2 WHERE id = $1 AND checked_before < $2;

-- name: AnswerFactCheck :execrows
-- A side answers once.
INSERT INTO fact_check_answer (id, check_id, debate_id, side, accepts, text, author_id) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (check_id, side) WHERE side IS NOT NULL DO NOTHING;

-- name: ContestFactCheck :exec
INSERT INTO fact_check_answer (id, check_id, debate_id, user_id, accepts, text) VALUES ($1, $2, $3, $4, false, $5)
ON CONFLICT (check_id, user_id) WHERE user_id IS NOT NULL DO UPDATE SET text = excluded.text;

-- name: DeleteFactCheckAnswersByUser :exec
DELETE FROM fact_check_answer WHERE sqlc.arg(user_id)::uuid IN (user_id, author_id);
