-- Debates that moderation archived or deleted. Their sub-questions go with them, and come back with them: those that were
-- set aside on their own before stay so.

-- name: ArchiveDebate :exec
UPDATE debate SET archived_at = now() WHERE (id = $1 OR parent_id = $1) AND archived_at IS NULL AND deleted_at IS NULL;

-- name: UnarchiveDebate :exec
UPDATE debate d SET archived_at = NULL FROM debate p
WHERE p.id = $1 AND (d.id = p.id OR d.parent_id = p.id) AND d.archived_at = p.archived_at;

-- name: DeleteDebate :exec
UPDATE debate SET deleted_at = now(), kept_visibility = visibility, kept_group = group_id, visibility = 'DELETED', group_id = NULL
WHERE (id = $1 OR parent_id = $1) AND deleted_at IS NULL;

-- name: RestoreDebate :exec
UPDATE debate d SET deleted_at = NULL, visibility = d.kept_visibility, group_id = d.kept_group, kept_visibility = NULL, kept_group = NULL
FROM debate p WHERE p.id = $1 AND (d.id = p.id OR d.parent_id = p.id) AND d.deleted_at = p.deleted_at;

-- name: AgentsAtWork :one
-- Whether agents debate, or look for a way out, in a debate or in one of its sub-questions.
SELECT (EXISTS (SELECT 1 FROM llm_exchange x JOIN debate d ON d.id = x.debate_id WHERE (d.id = sqlc.arg('id') OR d.parent_id = sqlc.arg('id')) AND x.ended_at IS NULL)
  OR EXISTS (SELECT 1 FROM debate_resolution r JOIN debate d ON d.id = r.debate_id WHERE (d.id = sqlc.arg('id') OR d.parent_id = sqlc.arg('id')) AND r.ended_at IS NULL))::bool;

-- name: MaySetAside :one
-- The moderators of the platform for a public debate, those of its group, and administrators for any.
SELECT (sqlc.arg('admin')::bool OR sqlc.arg('moderator')::bool AND COALESCE(d.kept_visibility, d.visibility) = 'PUBLIC'
  OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = COALESCE(d.kept_group, d.group_id) AND m.user_id = sqlc.arg('user_id') AND m.role IN ('OWNER', 'MODERATOR')))::bool
FROM debate d WHERE d.id = sqlc.arg('id');

-- name: ListSetAside :many
-- What the same people see of the debates set aside, the latest first, without the sub-questions that went with theirs.
SELECT d.id, d.title, d.question, d.archived_at, d.deleted_at, u.handle AS author, COALESCE(a.reason, '')::text AS reason, COALESCE(a.moderator, '')::text AS moderator
FROM debate d JOIN app_user u ON u.id = d.created_by
LEFT JOIN LATERAL (SELECT x.reason, m.handle AS moderator FROM moderation_action x JOIN app_user m ON m.id = x.moderator_id
  WHERE x.target_type = 'debate' AND x.target_id = d.id ORDER BY x.created_at DESC LIMIT 1) a ON true
WHERE (d.archived_at IS NOT NULL OR d.deleted_at IS NOT NULL)
  AND NOT EXISTS (SELECT 1 FROM debate p WHERE p.id = d.parent_id AND p.deleted_at IS NOT DISTINCT FROM d.deleted_at AND p.archived_at IS NOT DISTINCT FROM d.archived_at)
  AND (sqlc.arg('admin')::bool OR sqlc.arg('moderator')::bool AND COALESCE(d.kept_visibility, d.visibility) = 'PUBLIC'
    OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = COALESCE(d.kept_group, d.group_id) AND m.user_id = sqlc.arg('user_id') AND m.role IN ('OWNER', 'MODERATOR')))
ORDER BY COALESCE(d.deleted_at, d.archived_at) DESC, d.id
LIMIT sqlc.arg('max_results');
