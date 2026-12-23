-- name: CreateNotification :exec
INSERT INTO notification (id, user_id, type, debate_id, subject_type, subject_id, actor_id)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListNotifications :many
SELECT n.*, a.handle AS actor_handle
FROM notification n LEFT JOIN app_user a ON a.id = n.actor_id
WHERE n.user_id = sqlc.arg('user_id')
ORDER BY n.created_at DESC
LIMIT sqlc.arg('max_results');

-- name: CountUnreadNotifications :one
SELECT count(*)::int FROM notification WHERE user_id = $1 AND read_at IS NULL;

-- name: MarkAllNotificationsRead :exec
UPDATE notification SET read_at = now() WHERE user_id = $1 AND read_at IS NULL;

-- name: MarkNotificationsRead :exec
UPDATE notification SET read_at = now()
WHERE user_id = sqlc.arg('user_id') AND id = ANY(sqlc.arg('ids')::uuid[]) AND read_at IS NULL;

-- name: ListReviewableDebates :many
-- Debates where this user takes part and others' proposals await review — with counts.
WITH mine AS (
  SELECT debate_id FROM contribution WHERE author_id = sqlc.arg('user_id')
  UNION SELECT debate_id FROM inference WHERE created_by = sqlc.arg('user_id')
  UNION SELECT debate_id FROM conflict WHERE created_by = sqlc.arg('user_id')
  UNION SELECT ds.debate_id FROM debate_statement ds JOIN statement s ON s.id = ds.statement_id WHERE s.created_by = sqlc.arg('user_id')
), pending AS (
  SELECT debate_id FROM inference WHERE review_status = 'PROPOSED' AND created_by IS DISTINCT FROM sqlc.arg('user_id')
  UNION ALL
  SELECT debate_id FROM conflict WHERE review_status = 'PROPOSED' AND created_by IS DISTINCT FROM sqlc.arg('user_id')
)
SELECT d.id, d.title, count(*)::int AS awaiting
FROM pending p JOIN mine USING (debate_id) JOIN debate d ON d.id = p.debate_id
GROUP BY d.id, d.title
ORDER BY awaiting DESC;
