-- name: AddStep :exec
INSERT INTO thesis_step (id, debate_id, statement_id, conflict_id, words_id, version_id, granted, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListSteps :many
-- Oldest first, each with what its thesis says from there on.
SELECT sqlc.embed(s), v.text AS thesis FROM thesis_step s JOIN statement v ON v.id = s.version_id
WHERE s.debate_id = $1
ORDER BY s.created_at, s.id;

-- name: ListAnsweredConflicts :many
-- The objections that a step answered, but for those whose answer was withdrawn since.
SELECT conflict_id FROM thesis_step WHERE debate_id = $1 AND NOT claim_withdrawn(words_id);
