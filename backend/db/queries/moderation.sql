-- name: CreateReport :one
INSERT INTO moderation_report (id, reporter_id, target_type, target_id, reason, details)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListReports :many
-- Moderation queue: reports with how many reports the same target has received.
SELECT r.*, u.handle AS reporter_handle,
       count(*) OVER (PARTITION BY r.target_type, r.target_id)::int AS reports_on_target
FROM moderation_report r JOIN app_user u ON u.id = r.reporter_id
WHERE (sqlc.arg('status')::text = 'ALL' OR r.status::text = sqlc.arg('status')::text)
ORDER BY r.created_at
LIMIT sqlc.arg('max_results');

-- name: ContributionTextAt :one
-- What a post said when it was reported: its author can edit it since.
SELECT COALESCE((SELECT v.text FROM contribution_version v
                 WHERE v.contribution_id = c.id AND v.since <= sqlc.arg('at')::timestamptz AND c.edited_at > sqlc.arg('at')::timestamptz
                 ORDER BY v.since DESC LIMIT 1), c.text)::text AS text
FROM contribution c WHERE c.id = sqlc.arg('id');

-- name: GetReport :one
SELECT * FROM moderation_report WHERE id = $1;

-- name: ResolveReport :exec
UPDATE moderation_report
SET status = sqlc.arg('status'), resolution = sqlc.arg('resolution'), resolved_by = sqlc.arg('resolved_by'), resolved_at = now()
WHERE id = sqlc.arg('id');

-- name: ResolveReportsOnTarget :exec
-- One action settles every open report about the same target.
UPDATE moderation_report
SET status = sqlc.arg('status'), resolution = sqlc.arg('resolution'), resolved_by = sqlc.arg('resolved_by'), resolved_at = now()
WHERE target_type = sqlc.arg('target_type') AND target_id = sqlc.arg('target_id') AND status IN ('OPEN', 'TRIAGED');

-- name: CreateModerationAction :one
INSERT INTO moderation_action (id, report_id, moderator_id, action, target_type, target_id, affected_user, reason)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetModerationAction :one
SELECT * FROM moderation_action WHERE id = $1;

-- name: ListModerationActions :many
-- The audit log (pending appeals first when asked for).
SELECT a.*, m.handle AS moderator_handle, au.handle AS affected_handle
FROM moderation_action a
JOIN app_user m ON m.id = a.moderator_id
LEFT JOIN app_user au ON au.id = a.affected_user
WHERE (NOT sqlc.arg('pending_appeals_only')::bool OR a.appeal_status = 'PENDING')
ORDER BY a.created_at DESC
LIMIT sqlc.arg('max_results');

-- name: AppealModerationAction :one
UPDATE moderation_action
SET appeal_status = 'PENDING', appeal_text = sqlc.arg('appeal_text'), appealed_at = now()
WHERE id = sqlc.arg('id') AND appeal_status = 'NONE'
RETURNING *;

-- name: DecideAppeal :one
UPDATE moderation_action
SET appeal_status = sqlc.arg('appeal_status'), appeal_decided_by = sqlc.arg('decided_by'),
    appeal_reason = sqlc.arg('appeal_reason'), appeal_decided_at = now()
WHERE id = sqlc.arg('id') AND appeal_status = 'PENDING'
RETURNING *;

-- name: HideTarget :exec
INSERT INTO moderation_hidden (target_type, target_id, action_id) VALUES ($1, $2, $3)
ON CONFLICT (target_type, target_id) DO UPDATE SET action_id = EXCLUDED.action_id, hidden_at = now();

-- name: UnhideTarget :exec
DELETE FROM moderation_hidden WHERE target_type = $1 AND target_id = $2;

-- name: ListHidden :many
SELECT target_id FROM moderation_hidden
WHERE target_type = sqlc.arg('target_type') AND target_id = ANY(sqlc.arg('ids')::uuid[]);

-- name: SetUserModerationStatus :exec
UPDATE app_user SET moderation_status = $2 WHERE id = $1;

-- name: SetUserRoleByHandle :one
UPDATE app_user SET role = $2 WHERE handle = $1 RETURNING *;

-- name: SetUserRole :exec
UPDATE app_user SET role = $2 WHERE id = $1;

-- name: GetUserByHandle :one
SELECT * FROM app_user WHERE handle = $1;

-- name: RetractConflict :exec
-- Its author, who may have withdrawn it before, can no longer put it back.
UPDATE conflict SET review_status = 'RETRACTED', withdrawn_at = NULL WHERE id = $1;

-- name: ReopenConflict :exec
-- Reversal of a retraction: the objection goes back to peer review.
UPDATE conflict SET review_status = 'PROPOSED', reviewed_by = NULL, reviewed_at = NULL WHERE id = $1;

-- name: CountUserStatements :one
-- The claims a participant made. Revising one, or withdrawing it, does not make another.
SELECT count(*)::int FROM statement WHERE created_by = $1 AND supersedes IS NULL;
