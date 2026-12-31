-- name: ListReadableClaims :many
-- The claims in French of the debates that the viewer can see, as they are worded now, the latest first. One that
-- several debates have comes once for each.
SELECT s.id, s.canonical_id::uuid AS canonical_id, s.text, ds.debate_id
FROM debate_statement ds
JOIN statement s ON s.id = ds.statement_id
JOIN debate d ON d.id = ds.debate_id
WHERE d.archived_at IS NULL AND (d.visibility = 'PUBLIC'
       OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND (s.language = 'fr' OR s.language LIKE 'fr-%')
  AND s.status <> 'RETRACTED'
  AND NOT EXISTS (SELECT 1 FROM statement n WHERE n.supersedes = s.id)
  AND NOT EXISTS (SELECT 1 FROM moderation_hidden h WHERE h.target_type = 'statement' AND h.target_id = s.id)
ORDER BY s.created_at DESC, s.id, ds.added_at, ds.debate_id
LIMIT sqlc.arg('max_results');

-- name: ListReadableConceptNames :many
-- What people define in the debates in French that the viewer can see.
SELECT DISTINCT c.name FROM debate_concept c JOIN debate d ON d.id = c.debate_id
WHERE d.archived_at IS NULL AND (d.visibility = 'PUBLIC'
       OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = d.group_id AND m.user_id = sqlc.narg('viewer')))
  AND (d.language = 'fr' OR d.language LIKE 'fr-%')
ORDER BY c.name;

-- name: ListLargerQuestions :many
-- The questions of the debates that these ones come from, when the viewer can see them.
SELECT d.id, p.question FROM debate d JOIN debate p ON p.id = d.parent_id
WHERE d.id = ANY(sqlc.arg(ids)::uuid[])
  AND (p.visibility = 'PUBLIC'
       OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = p.group_id AND m.user_id = sqlc.narg('viewer')));

-- name: ListIdeas :many
SELECT * FROM idea ORDER BY created_at, id;

-- name: ListIdeaNames :many
SELECT * FROM idea_name ORDER BY created_at, id;

-- name: ListDismissedExpressions :many
SELECT * FROM dismissed_expression ORDER BY created_at, id;

-- name: OpenIdea :exec
INSERT INTO idea (id, created_by) VALUES ($1, $2);

-- name: CloseIdea :exec
DELETE FROM idea WHERE id = $1;

-- name: DefineIdea :exec
UPDATE idea SET definition = $2, defined_by = $3, defined_at = now() WHERE id = $1;

-- name: NameIdea :exec
INSERT INTO idea_name (id, idea_id, name, created_by) VALUES ($1, $2, $3, $4);

-- name: RemoveIdeaName :exec
DELETE FROM idea_name WHERE id = $1;

-- name: DismissExpression :exec
INSERT INTO dismissed_expression (id, name, created_by) VALUES ($1, $2, $3);

-- name: GetDismissedExpression :one
SELECT * FROM dismissed_expression WHERE id = $1;

-- name: ProposeExpressionAgain :exec
DELETE FROM dismissed_expression WHERE id = $1;

-- name: LockIdeas :exec
-- Two people do not give the same name at once.
SELECT pg_advisory_xact_lock(hashtext('ideas'));

-- name: EraseIdeaDefinitionsByUser :exec
UPDATE idea SET definition = '', defined_by = NULL, defined_at = NULL WHERE defined_by = sqlc.arg(user_id)::uuid;
