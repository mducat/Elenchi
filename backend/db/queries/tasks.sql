-- name: CreateResearchTask :one
INSERT INTO research_task (id, debate_id, title, description, closure_criteria, owner_id, due_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListDebateTasks :many
SELECT * FROM research_task WHERE debate_id = $1 ORDER BY created_at;
