-- name: GetSituation :one
SELECT * FROM situation WHERE debate_id = $1;

-- name: ListStartingFacts :many
SELECT * FROM starting_fact WHERE debate_id = $1 ORDER BY position;

-- name: ListStartingFactDisputes :many
SELECT sqlc.embed(a), u.handle, u.deleted_at AS author_deleted_at
FROM starting_fact_dispute a LEFT JOIN app_user u ON u.id = a.user_id
WHERE a.debate_id = $1 ORDER BY a.created_at, a.id;

-- name: AddSituation :execrows
INSERT INTO situation (debate_id, exchange_id, missing) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: AddStartingFact :exec
INSERT INTO starting_fact (id, debate_id, position, kind, text, caveat, source_url, source_title) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: DisputeStartingFact :exec
-- A side says it once.
INSERT INTO starting_fact_dispute (id, fact_id, debate_id, side, text, author_id) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (fact_id, side) WHERE side IS NOT NULL DO NOTHING;

-- name: ContestStartingFact :exec
INSERT INTO starting_fact_dispute (id, fact_id, debate_id, user_id, text) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (fact_id, user_id) WHERE user_id IS NOT NULL DO UPDATE SET text = excluded.text;

-- name: DeleteStartingFactDisputesByUser :exec
DELETE FROM starting_fact_dispute WHERE sqlc.arg(user_id)::uuid IN (user_id, author_id);
