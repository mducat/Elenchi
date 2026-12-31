-- name: ListPredictions :many
SELECT sqlc.embed(p), u.handle, r.handle AS reader, z.handle AS settler
FROM prediction p JOIN app_user u ON u.id = p.author_id LEFT JOIN app_user r ON r.id = p.result_by LEFT JOIN app_user z ON z.id = p.settled_by
WHERE p.debate_id = $1 ORDER BY p.created_at, p.id;

-- name: ListForecasts :many
SELECT sqlc.embed(f), u.handle FROM prediction_forecast f JOIN app_user u ON u.id = f.author_id WHERE f.debate_id = $1 ORDER BY lower(f.side);

-- name: ListPredictionObjections :many
SELECT sqlc.embed(o), u.handle, r.handle AS replier FROM prediction_objection o JOIN app_user u ON u.id = o.author_id LEFT JOIN app_user r ON r.id = o.replied_by
WHERE o.debate_id = $1 ORDER BY o.created_at, o.id;

-- name: AddPrediction :exec
INSERT INTO prediction (id, debate_id, past, measure, unit, margin, start, url, backup_url, due, void_if, author_id, model)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);

-- name: ChangePrediction :exec
UPDATE prediction SET measure = $2, unit = $3, margin = $4, start = $5, url = $6, backup_url = $7, due = $8, void_if = $9, changed_at = clock_timestamp()
WHERE id = $1 AND sealed_at IS NULL;

-- name: KeepForecasts :exec
-- Whoever changes the measure knows what they forecast.
UPDATE prediction_forecast SET written_at = clock_timestamp() WHERE prediction_id = $1 AND author_id = $2;

-- name: DeletePrediction :exec
DELETE FROM prediction WHERE id = $1 AND sealed_at IS NULL;

-- name: SetForecast :exec
INSERT INTO prediction_forecast (id, prediction_id, debate_id, side, low, high, why, said_on, said_url, author_id, model)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (prediction_id, lower(side)) DO UPDATE SET side = EXCLUDED.side, low = EXCLUDED.low, high = EXCLUDED.high, why = EXCLUDED.why,
  said_on = EXCLUDED.said_on, said_url = EXCLUDED.said_url, author_id = EXCLUDED.author_id, model = EXCLUDED.model, written_at = clock_timestamp();

-- name: DeleteForecast :exec
DELETE FROM prediction_forecast WHERE id = $1;

-- name: SealPrediction :exec
UPDATE prediction SET sealed_at = clock_timestamp() WHERE id = $1 AND sealed_at IS NULL;

-- name: ObjectToPrediction :exec
INSERT INTO prediction_objection (id, prediction_id, debate_id, to_result, text, author_id, model) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ReplyToPredictionObjection :exec
UPDATE prediction_objection SET reply = $2, replied_by = $3, reply_model = $4, replied_at = clock_timestamp() WHERE id = $1;

-- name: SetPredictionResult :exec
UPDATE prediction SET outcome = $2, readings = $3, result_url = $4, result_note = $5, result_by = $6, result_model = $7, result_at = clock_timestamp()
WHERE id = $1 AND sealed_at IS NOT NULL AND settled_at IS NULL;

-- name: SettlePrediction :exec
UPDATE prediction SET settled_by = $2, settled_why = $3, settled_at = clock_timestamp() WHERE id = $1 AND outcome IS NOT NULL AND settled_at IS NULL;

-- name: ExplainForecast :exec
UPDATE prediction_forecast SET afterwards = $2 WHERE id = $1;

-- name: DeletePredictionsByUser :exec
-- What a model wrote for them stays, without their name. So does what others forecast or object to, and whatever was sealed.
DELETE FROM prediction p WHERE p.author_id = $1 AND p.model IS NULL AND p.sealed_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM prediction_forecast f WHERE f.prediction_id = p.id AND f.author_id <> p.author_id)
  AND NOT EXISTS (SELECT 1 FROM prediction_objection o WHERE o.prediction_id = p.id AND o.author_id <> p.author_id);

-- name: DeleteForecastsByUser :exec
DELETE FROM prediction_forecast f USING prediction p WHERE p.id = f.prediction_id AND p.sealed_at IS NULL AND f.author_id = $1 AND f.model IS NULL;

-- name: EraseForecastsByUser :exec
-- The figures of those that were sealed stay.
UPDATE prediction_forecast SET why = CASE WHEN model IS NULL THEN NULL ELSE why END, afterwards = NULL WHERE author_id = $1;

-- name: DeletePredictionObjectionsByUser :exec
DELETE FROM prediction_objection WHERE author_id = $1 AND model IS NULL;

-- name: ErasePredictionRepliesByUser :exec
UPDATE prediction_objection SET reply = NULL WHERE replied_by = sqlc.arg('author')::uuid AND reply_model IS NULL;

-- name: ErasePredictionResultsByUser :exec
UPDATE prediction SET result_note = CASE WHEN result_by = sqlc.arg('author')::uuid AND result_model IS NULL THEN NULL ELSE result_note END,
  settled_why = CASE WHEN settled_by = sqlc.arg('author')::uuid THEN NULL ELSE settled_why END
WHERE sqlc.arg('author')::uuid IN (result_by, settled_by);

-- name: OpenPredictionPage :exec
-- For nobody any more, or for somebody when the date comes, or again if it was done already.
UPDATE prediction SET open_for = $2, opened_at = NULL WHERE id = $1 AND sealed_at IS NOT NULL AND outcome IS NULL;

-- name: TakeDuePredictions :many
-- Those whose date has come, each once, unless somebody gave the figure already or the debate became private.
UPDATE prediction p SET opened_at = clock_timestamp() FROM debate d
WHERE d.id = p.debate_id AND d.visibility = 'PUBLIC' AND d.archived_at IS NULL AND p.open_for IS NOT NULL AND p.opened_at IS NULL
  AND p.sealed_at IS NOT NULL AND p.outcome IS NULL AND p.due <= current_date RETURNING p.*;

-- name: ClosePredictionPagesByUser :exec
UPDATE prediction SET open_for = NULL WHERE open_for = sqlc.arg('user_id')::uuid;
