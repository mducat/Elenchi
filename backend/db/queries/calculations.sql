-- name: GetCalculation :one
SELECT sqlc.embed(c), u.handle FROM calculation c JOIN app_user u ON u.id = c.author_id WHERE c.debate_id = $1;

-- name: SetCalculation :exec
-- Another one takes the place of the former while nothing hangs on it.
INSERT INTO calculation (debate_id, content, first, author_id, model) VALUES ($1, sqlc.arg('content'), sqlc.arg('content'), $2, $3)
ON CONFLICT (debate_id) DO UPDATE SET content = EXCLUDED.content, first = EXCLUDED.first, author_id = EXCLUDED.author_id, model = EXCLUDED.model, created_at = clock_timestamp();

-- name: ChangeCalculation :exec
UPDATE calculation SET content = $2 WHERE debate_id = $1;

-- name: DeleteCalculation :exec
DELETE FROM calculation WHERE debate_id = $1;

-- name: ListCalculationVersions :many
SELECT sqlc.embed(v), u.handle FROM calculation_version v JOIN app_user u ON u.id = v.author_id WHERE v.debate_id = $1 ORDER BY v.created_at, v.id;

-- name: AddCalculationVersion :exec
INSERT INTO calculation_version (id, debate_id, name, answer, reading, left_out, changes, first_changes, author_id, model)
VALUES ($1, $2, $3, $4, $5, $6, sqlc.arg('changes'), sqlc.arg('changes'), $7, $8);

-- name: ChangeCalculationVersion :exec
UPDATE calculation_version SET changes = $2, behind = $3 WHERE id = $1;

-- name: ConcludeCalculationVersion :exec
UPDATE calculation_version SET first_answer = CASE WHEN answer = sqlc.arg('answer') THEN first_answer ELSE coalesce(first_answer, answer) END,
  answer = sqlc.arg('answer'), reading = sqlc.arg('reading') WHERE id = $1;

-- name: DeleteCalculationVersion :exec
DELETE FROM calculation_version WHERE id = $1;

-- name: ListCalculationCritiques :many
SELECT sqlc.embed(k), u.handle, r.handle AS replier FROM calculation_critique k JOIN app_user u ON u.id = k.author_id
  LEFT JOIN app_user r ON r.id = k.replied_by
WHERE k.debate_id = $1 ORDER BY k.created_at, k.id;

-- name: AddCalculationCritique :exec
INSERT INTO calculation_critique (id, debate_id, version_id, kind, target, text, changes, was, would, url, quote, speaker, author_id, model)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: ReplyToCalculationCritique :exec
UPDATE calculation_critique SET verdict = $2, reply = $3, reply_changes = $4, replied_by = $5, reply_model = $6, not_applied = $7, replied_at = clock_timestamp() WHERE id = $1;

-- name: DeleteCalculationCritique :exec
DELETE FROM calculation_critique WHERE id = $1;

-- name: DeleteCalculationCritiquesByUser :exec
-- What a model wrote for them stays, without their name. So does a calculation that others changed or criticised.
DELETE FROM calculation_critique WHERE author_id = $1 AND model IS NULL;

-- name: DeleteCalculationVersionsByUser :exec
DELETE FROM calculation_version WHERE author_id = $1 AND model IS NULL;

-- name: EraseCalculationRepliesByUser :exec
UPDATE calculation_critique SET reply = NULL WHERE replied_by = sqlc.arg('author')::uuid AND reply_model IS NULL;

-- name: DeleteCalculationsByUser :exec
DELETE FROM calculation c WHERE c.author_id = $1 AND c.model IS NULL AND NOT EXISTS (SELECT 1 FROM calculation_version v WHERE v.debate_id = c.debate_id)
  AND NOT EXISTS (SELECT 1 FROM calculation_critique k WHERE k.debate_id = c.debate_id);

-- name: ListCalculationSteps :many
SELECT * FROM calculation_step WHERE exchange_id = $1 ORDER BY created_at;

-- name: AddCalculationStep :exec
INSERT INTO calculation_step (exchange_id, debate_id, step, camp, note) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING;
