-- name: LockDebate :one
SELECT * FROM debate WHERE id = $1 FOR UPDATE;

-- name: SetDebateConcluded :exec
UPDATE debate SET concluded_at = $2 WHERE id = $1;

-- name: CreateConclusion :one
INSERT INTO conclusion (debate_id, number, snapshot_id, content, concluded_by, concluded_at)
SELECT sqlc.arg('debate_id')::uuid, COALESCE(max(c.number), 0) + 1, sqlc.arg('snapshot_id')::uuid, sqlc.arg('content')::jsonb,
       sqlc.arg('concluded_by')::uuid, sqlc.arg('concluded_at')::timestamptz
FROM conclusion c WHERE c.debate_id = sqlc.arg('debate_id')
RETURNING number;

-- name: ReopenConclusion :one
-- The last one: the debate is concluded.
UPDATE conclusion c SET reopened_by = sqlc.arg('reopened_by')::uuid, reopened_at = now(), reopened_for = sqlc.arg('reason')::text
WHERE c.debate_id = sqlc.arg('debate_id') AND c.reopened_at IS NULL
RETURNING number;

-- name: ListConclusions :many
SELECT c.number, c.concluded_at, u.handle AS concluded_by, c.reopened_at, r.handle AS reopened_by, c.reopened_for
FROM conclusion c JOIN app_user u ON u.id = c.concluded_by LEFT JOIN app_user r ON r.id = c.reopened_by
WHERE c.debate_id = $1
ORDER BY c.number DESC;

-- name: GetConclusion :one
SELECT c.content, s.content AS words, s.content_hash
FROM conclusion c JOIN snapshot s ON s.id = c.snapshot_id
WHERE c.debate_id = $1 AND c.number = $2;

-- name: ListDebatePeople :many
-- Who took part in a debate: they opened it, or wrote, sourced, answered, reviewed or looked for something in it.
SELECT u.id, u.handle
FROM (
  SELECT d.created_by AS id, d.created_at AS since FROM debate d WHERE d.id = sqlc.arg('debate_id')
  UNION ALL SELECT c.author_id, c.created_at FROM contribution c
    WHERE c.debate_id = sqlc.arg('debate_id') AND c.visibility = 'PUBLIC' AND c.redacted_at IS NULL AND c.withdrawn_at IS NULL
  UNION ALL SELECT s.created_by, s.created_at FROM statement s JOIN debate_statement ds ON ds.statement_id = s.id
    WHERE ds.debate_id = sqlc.arg('debate_id')
  UNION ALL SELECT ss.created_by, ss.created_at FROM statement_source ss JOIN debate_statement ds ON ds.statement_id = ss.statement_id
    WHERE ds.debate_id = sqlc.arg('debate_id') AND source_shown_in(ss.group_id, ds.debate_id)
  UNION ALL SELECT i.created_by, i.created_at FROM inference i WHERE i.debate_id = sqlc.arg('debate_id')
  UNION ALL SELECT k.created_by, k.created_at FROM conflict k WHERE k.debate_id = sqlc.arg('debate_id')
  UNION ALL SELECT q.answered_by, q.created_at FROM critical_question q JOIN inference i ON i.id = q.inference_id
    WHERE i.debate_id = sqlc.arg('debate_id')
  UNION ALL SELECT r.reviewer_id, r.created_at FROM review r LEFT JOIN inference i ON i.id = r.inference_id LEFT JOIN conflict k ON k.id = r.conflict_id
    WHERE sqlc.arg('debate_id') IN (i.debate_id, k.debate_id)
  UNION ALL SELECT a.assessor_id, a.created_at FROM cq_assessment a JOIN critical_question q ON q.id = a.critical_question_id
    JOIN inference i ON i.id = q.inference_id WHERE i.debate_id = sqlc.arg('debate_id')
  UNION ALL SELECT t.created_by, t.created_at FROM research_task t WHERE t.debate_id = sqlc.arg('debate_id')
  UNION ALL SELECT o.created_by, o.created_at FROM research_outcome o JOIN research_task t ON t.id = o.task_id
    WHERE t.debate_id = sqlc.arg('debate_id')
) x JOIN app_user u ON u.id = x.id
GROUP BY u.id, u.handle
ORDER BY min(x.since), u.id;

-- name: AnyOpen :one
-- Whether one of these debates is neither concluded nor archived, whether one is archived, and whether people can write in one of them.
SELECT COALESCE(bool_or(concluded_at IS NULL AND archived_at IS NULL), false)::bool AS unconcluded,
       COALESCE(bool_or(archived_at IS NOT NULL), false)::bool AS archived,
       COALESCE(bool_or(concluded_at IS NULL AND archived_at IS NULL AND settings->>'participants' IS DISTINCT FROM 'MODELS'), false)::bool AS to_people
FROM debate WHERE id = ANY(sqlc.arg('ids')::uuid[]) AND deleted_at IS NULL;
