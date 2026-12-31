-- name: CreateNotification :exec
-- Unless this person asked not to be told of it.
INSERT INTO notification (id, user_id, type, debate_id, subject_type, subject_id, actor_id)
SELECT sqlc.arg('id'), u.id, sqlc.arg('type'), sqlc.narg('debate_id'), sqlc.arg('subject_type'), sqlc.arg('subject_id'), sqlc.narg('actor_id')
FROM app_user u
WHERE u.id = sqlc.arg('user_id')
  AND NOT (sqlc.arg('type')::text IN ('DEBATE_CONCLUDED', 'DEBATE_REOPENED', 'QUESTION_REWORDED') AND u.settings->'tell_conclusions' IS NOT DISTINCT FROM 'false'::jsonb)
  AND NOT (sqlc.arg('type')::text = 'CLAIM_REPEATS' AND u.settings->'tell_repeats' IS NOT DISTINCT FROM 'false'::jsonb);

-- name: ListNotifications :many
SELECT n.*, a.handle AS actor_handle
FROM notification n LEFT JOIN app_user a ON a.id = n.actor_id
WHERE n.user_id = sqlc.arg('user_id')
  AND (n.type = 'MODERATION' OR NOT EXISTS (SELECT 1 FROM debate d WHERE d.id = n.debate_id AND d.deleted_at IS NOT NULL))
ORDER BY n.created_at DESC
LIMIT sqlc.arg('max_results');

-- name: CountUnreadNotifications :one
SELECT count(*)::int FROM notification n WHERE n.user_id = $1 AND n.read_at IS NULL
  AND (n.type = 'MODERATION' OR NOT EXISTS (SELECT 1 FROM debate d WHERE d.id = n.debate_id AND d.deleted_at IS NOT NULL));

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
), refused AS ( -- by this user: their authors asked for somebody else's opinion
  SELECT inference_id, conflict_id FROM review WHERE reviewer_id = sqlc.arg('user_id') AND reply IS NOT NULL AND outdated_at IS NULL
), pending AS (
  SELECT i.debate_id FROM inference i
  WHERE i.debate_id IN (SELECT debate_id FROM mine) AND i.review_status = 'PROPOSED' AND i.created_by IS DISTINCT FROM sqlc.arg('user_id')
    AND NOT argument_withdrawn(i.id)
    AND NOT EXISTS (SELECT 1 FROM refused r WHERE r.inference_id = i.id)
  UNION ALL
  SELECT k.debate_id FROM conflict k
  WHERE k.debate_id IN (SELECT debate_id FROM mine) AND k.review_status = 'PROPOSED' AND k.created_by IS DISTINCT FROM sqlc.arg('user_id')
    AND NOT claim_withdrawn(k.source_statement_id) AND NOT claim_withdrawn(k.target_statement_id)
    AND NOT argument_withdrawn(k.source_inference_id) AND NOT argument_withdrawn(k.target_inference_id)
    AND NOT EXISTS (SELECT 1 FROM refused r WHERE r.conflict_id = k.id)
  UNION ALL
  SELECT ds.debate_id FROM statement_relation r JOIN debate_statement ds ON ds.statement_id = r.from_id
  WHERE ds.debate_id IN (SELECT debate_id FROM mine) AND r.kind = 'DUPLICATE_OF' AND r.review_status = 'PROPOSED' AND r.created_by IS DISTINCT FROM sqlc.arg('user_id')
    AND EXISTS (SELECT 1 FROM debate_statement o WHERE o.debate_id = ds.debate_id AND o.statement_id = r.to_id)
    AND NOT claim_withdrawn(r.from_id) AND NOT claim_withdrawn(r.to_id)
)
SELECT d.id, d.title, count(*)::int AS awaiting
FROM pending p JOIN mine USING (debate_id) JOIN debate d ON d.id = p.debate_id
WHERE d.concluded_at IS NULL AND d.archived_at IS NULL AND d.deleted_at IS NULL
GROUP BY d.id, d.title
ORDER BY awaiting DESC;
