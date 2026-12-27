-- name: AddPlainQuestion :exec
INSERT INTO plain_question (statement_id, text, exchange_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: ListPlainQuestions :many
SELECT statement_id, text FROM plain_question WHERE statement_id = ANY(sqlc.arg(statements)::uuid[]);
