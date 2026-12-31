-- name: CreateGroup :one
INSERT INTO debate_group (id, name, description, invite_code, created_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetGroup :one
SELECT * FROM debate_group WHERE id = $1;

-- name: GetGroupByInvite :one
SELECT * FROM debate_group WHERE invite_code = $1;

-- name: RotateGroupInvite :one
UPDATE debate_group SET invite_code = $2 WHERE id = $1 RETURNING *;

-- name: AddGroupMember :exec
INSERT INTO group_member (group_id, user_id, role) VALUES ($1, $2, $3)
ON CONFLICT (group_id, user_id) DO NOTHING;

-- name: SetGroupMemberRole :execrows
UPDATE group_member SET role = $3 WHERE group_id = $1 AND user_id = $2;

-- name: RemoveGroupMember :execrows
DELETE FROM group_member WHERE group_id = $1 AND user_id = $2;

-- name: GetGroupMembership :one
SELECT role FROM group_member WHERE group_id = $1 AND user_id = $2;

-- name: CountGroupOwners :one
SELECT count(*) FROM group_member WHERE group_id = $1 AND role = 'OWNER';

-- name: ListUserGroups :many
SELECT g.*, m.role,
       (SELECT count(*) FROM group_member x WHERE x.group_id = g.id)::int AS member_count,
       (SELECT count(*) FROM debate d WHERE d.group_id = g.id AND d.parent_id IS NULL)::int AS debate_count
FROM debate_group g
JOIN group_member m ON m.group_id = g.id AND m.user_id = $1
ORDER BY g.name;

-- name: ListGroupMembers :many
SELECT u.id, u.handle, m.role, m.joined_at
FROM group_member m JOIN app_user u ON u.id = m.user_id
WHERE m.group_id = $1
ORDER BY CASE m.role WHEN 'OWNER' THEN 0 WHEN 'MODERATOR' THEN 1 ELSE 2 END, u.handle;

-- name: ListGroupDebates :many
-- Those archived come last.
SELECT * FROM debate WHERE group_id = $1 AND parent_id IS NULL ORDER BY archived_at IS NOT NULL, created_at DESC;

-- name: ListVisibleDebates :many
-- Public debates, plus the private debates of groups the viewer belongs to. Sub-questions are read from their debate.
SELECT d.* FROM debate d
WHERE d.parent_id IS NULL AND d.archived_at IS NULL AND (d.visibility = 'PUBLIC'
       OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND (sqlc.narg('before')::timestamptz IS NULL OR d.created_at < sqlc.narg('before'))
  AND (sqlc.narg('theme')::text IS NULL OR sqlc.narg('theme') = ANY (d.themes))
  AND (sqlc.narg('language')::text IS NULL OR split_part(lower(d.language), '-', 1) = sqlc.narg('language'))
ORDER BY d.created_at DESC
LIMIT $1;

-- name: CountVisibleThemes :many
-- How many of these debates have each theme.
SELECT t.theme::text AS theme, count(*) AS debates
FROM debate d CROSS JOIN LATERAL unnest(d.themes) AS t (theme)
WHERE d.parent_id IS NULL AND d.archived_at IS NULL AND (d.visibility = 'PUBLIC'
   OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND (sqlc.narg('language')::text IS NULL OR split_part(lower(d.language), '-', 1) = sqlc.narg('language'))
GROUP BY t.theme;

-- name: CountVisibleLanguages :many
-- How many of these debates are in each language, "fr-BE" being French.
SELECT split_part(lower(d.language), '-', 1)::text AS language, count(*) AS debates
FROM debate d
WHERE d.parent_id IS NULL AND d.archived_at IS NULL AND (d.visibility = 'PUBLIC'
   OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
GROUP BY 1
ORDER BY 2 DESC, 1;

-- name: DebateAccess :one
-- What a viewer may do in a debate: whether they see it, and their role in its group.
SELECT d.visibility, d.group_id,
       COALESCE((SELECT m.role::text FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')), '')::text AS group_role
FROM debate d WHERE d.id = $1;

-- name: KeyOpensDebate :one
-- Whether the key of an exchange opens a private debate: its own, the one that it is a sub-question of, or its sub-questions, as
-- long as who started it is in the group.
SELECT EXISTS (SELECT 1 FROM llm_exchange x JOIN llm_key k ON k.id = x.key_id JOIN debate own ON own.id = x.debate_id
  JOIN debate d ON d.id = sqlc.arg('debate_id') AND (d.id = own.id OR d.id = own.parent_id OR d.parent_id = own.id)
  JOIN group_member m ON m.group_id = d.group_id AND m.user_id = k.user_id
  WHERE k.id = sqlc.arg('key_id'))::bool;

-- name: DebatesOfObject :many
-- The debates an object belongs to, to authorize requests addressed by object id.
SELECT DISTINCT x.debate_id::uuid AS debate_id FROM (
  SELECT c.debate_id FROM contribution c WHERE sqlc.arg('kind')::text = 'contribution' AND c.id = sqlc.arg('id')
  UNION ALL SELECT i.debate_id FROM inference i WHERE sqlc.arg('kind')::text = 'inference' AND i.id = sqlc.arg('id')
  UNION ALL SELECT c.debate_id FROM conflict c WHERE sqlc.arg('kind')::text = 'conflict' AND c.id = sqlc.arg('id')
  UNION ALL SELECT i.debate_id FROM critical_question q JOIN inference i ON i.id = q.inference_id
    WHERE sqlc.arg('kind')::text = 'critical_question' AND q.id = sqlc.arg('id')
  UNION ALL SELECT e.debate_id FROM evaluation e WHERE sqlc.arg('kind')::text = 'evaluation' AND e.id = sqlc.arg('id')
  UNION ALL SELECT t.debate_id FROM research_task t WHERE sqlc.arg('kind')::text = 'task' AND t.id = sqlc.arg('id')
  UNION ALL SELECT x.debate_id FROM claim_set x WHERE sqlc.arg('kind')::text = 'claim_set' AND x.id = sqlc.arg('id')
  UNION ALL SELECT d.id FROM debate d WHERE sqlc.arg('kind')::text = 'debate' AND d.id = sqlc.arg('id')
  UNION ALL SELECT d FROM statement_debates(sqlc.arg('id')) AS d WHERE sqlc.arg('kind')::text = 'statement'
) x;

-- name: GroupModeratedDebates :many
-- Debates whose group the user moderates (owners and moderators), even deleted.
SELECT d.id FROM debate d
JOIN group_member m ON m.group_id = COALESCE(d.kept_group, d.group_id) AND m.user_id = $1 AND m.role IN ('OWNER', 'MODERATOR');

-- name: IsGroupModerator :one
SELECT EXISTS (SELECT 1 FROM group_member WHERE user_id = $1 AND role IN ('OWNER', 'MODERATOR'))::bool;

-- name: SetDebateGroup :exec
-- Its sub-questions go with it.
UPDATE debate SET group_id = $2, visibility = $3 WHERE id = $1 OR parent_id = $1;

-- name: SearchDebates :many
-- Debates whose title or question matches, among those the viewer can see.
SELECT sqlc.embed(d),
       GREATEST(similarity(d.title, sqlc.arg('q')::text), similarity(d.question, sqlc.arg('q')::text))::float8 AS score
FROM debate d
WHERE d.archived_at IS NULL AND (d.visibility = 'PUBLIC'
       OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND (d.title ILIKE sqlc.arg('pattern')::text OR d.question ILIKE sqlc.arg('pattern')::text
       OR d.title % sqlc.arg('q')::text OR d.question % sqlc.arg('q')::text)
ORDER BY (d.title ILIKE sqlc.arg('pattern')::text OR d.question ILIKE sqlc.arg('pattern')::text) DESC, score DESC, d.created_at DESC
LIMIT sqlc.arg('max_results');
