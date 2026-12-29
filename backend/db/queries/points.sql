-- name: ListPointPosts :many
-- The messages placed on the points of a debate, oldest first, without those that nobody reads any more.
SELECT sqlc.embed(p), c.author_id, u.handle, c.text, c.created_at
FROM point_post p JOIN contribution c ON c.id = p.contribution_id JOIN app_user u ON u.id = c.author_id
WHERE p.debate_id = $1 AND c.withdrawn_at IS NULL AND c.redacted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'contribution' AND h.target_id = c.id)
ORDER BY c.created_at, c.id;

-- name: GetPointPost :one
SELECT * FROM point_post WHERE contribution_id = $1;

-- name: PlacePost :exec
INSERT INTO point_post (contribution_id, debate_id, point_id, statement_id, adds, view, answers, limits) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (contribution_id) DO UPDATE SET statement_id = EXCLUDED.statement_id, view = EXCLUDED.view, answers = EXCLUDED.answers, limits = EXCLUDED.limits;

-- name: ListAddedViews :many
-- The claims that somebody added as a view on a point, by their first version.
SELECT p.point_id, p.statement_id::uuid AS statement_id, c.author_id, c.created_at
FROM point_post p JOIN contribution c ON c.id = p.contribution_id
WHERE p.debate_id = $1 AND p.adds
ORDER BY c.created_at, c.id;

-- name: ListAnswerDates :many
-- When the possible answers of a debate were added, and by whom, by their first version.
SELECT statement_id, created_by, created_at FROM debate_answer WHERE debate_id = $1;

-- name: ListPointChoices :many
SELECT point_id, view FROM point_choice WHERE user_id = $1 AND debate_id = $2;

-- name: SetPointChoice :exec
INSERT INTO point_choice (user_id, debate_id, point_id, view) VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, point_id) DO UPDATE SET view = EXCLUDED.view, chosen_at = now();

-- name: DropPointChoice :exec
DELETE FROM point_choice WHERE user_id = $1 AND point_id = $2;

-- name: DeletePointChoicesByUser :exec
DELETE FROM point_choice WHERE user_id = $1;

-- name: ListPointChoicesByUser :many
SELECT debate_id, point_id, view, chosen_at FROM point_choice WHERE user_id = $1 ORDER BY chosen_at, point_id;

-- name: Visit :exec
-- Coming back within half an hour goes on with the same visit, unless what is new was read.
INSERT INTO debate_visit (user_id, debate_id) VALUES (sqlc.arg('user_id'), sqlc.arg('debate_id'))
ON CONFLICT (user_id, debate_id) DO UPDATE SET seen_at = now(),
  since = CASE WHEN sqlc.arg('read')::bool THEN now() WHEN debate_visit.seen_at < now() - interval '30 minutes' THEN debate_visit.seen_at ELSE debate_visit.since END;

-- name: LastVisit :one
SELECT since FROM debate_visit WHERE user_id = $1 AND debate_id = $2;

-- name: DeleteVisitsByUser :exec
DELETE FROM debate_visit WHERE user_id = $1;

-- name: ListVisitsByUser :many
SELECT debate_id, seen_at FROM debate_visit WHERE user_id = $1 ORDER BY seen_at, debate_id;

-- name: ListAcceptedInDebate :many
-- The claims of a debate that somebody accepts, by their first version.
SELECT DISTINCT a.statement_id::uuid AS statement_id FROM acceptance a
JOIN statement s ON s.canonical_id = a.statement_id JOIN debate_statement ds ON ds.statement_id = s.id
WHERE a.user_id = $1 AND ds.debate_id = $2;

-- name: ListInOrder :many
-- What people and agents wrote in a debate, oldest first: the messages, and the claims of agents, which are in none.
SELECT 'POST'::text AS kind, c.id, c.author_id, u.handle, c.text, c.created_at, c.withdrawn_at, c.redacted_at
FROM contribution c JOIN app_user u ON u.id = c.author_id WHERE c.debate_id = $1 AND c.visibility = 'PUBLIC'
UNION ALL
SELECT 'CLAIM', h.id, root.created_by, ''::text, h.text, root.created_at, NULL, NULL
FROM debate_statement ds JOIN statement h ON h.id = ds.statement_id JOIN statement root ON root.id = h.canonical_id
WHERE ds.debate_id = $1 AND h.status <> 'RETRACTED' AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = h.id)
  AND EXISTS (SELECT 1 FROM llm_proposal p WHERE p.statement_id = root.id AND root.created_at >= p.accepted_at)
ORDER BY 6, 2;
