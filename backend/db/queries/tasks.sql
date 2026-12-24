-- name: CreateResearchTask :one
INSERT INTO research_task (id, debate_id, title, description, closure_criteria, owner_id, due_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListDebateTasks :many
-- Each with what it last came to, even when somebody took it up again since.
SELECT sqlc.embed(t), o.status AS outcome, o.note, o.created_at AS ended_at, u.handle AS ended_by
FROM research_task t
LEFT JOIN research_outcome o ON o.task_id = t.id
  AND NOT EXISTS (SELECT 1 FROM research_outcome n WHERE n.task_id = t.id AND n.created_at > o.created_at)
LEFT JOIN app_user u ON u.id = o.created_by
WHERE t.debate_id = $1
ORDER BY t.created_at;

-- name: GetTask :one
SELECT * FROM research_task WHERE id = $1;

-- name: LockTask :one
SELECT * FROM research_task WHERE id = $1 FOR UPDATE;

-- name: SetTaskStatus :exec
UPDATE research_task SET status = $2, updated_at = now() WHERE id = $1;

-- name: AddResearchOutcome :exec
INSERT INTO research_outcome (id, task_id, status, note, created_by) VALUES ($1, $2, $3, $4, $5);
